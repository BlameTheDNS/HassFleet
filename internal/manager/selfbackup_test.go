package manager

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/BlameTheDNS/HassFleet/internal/connector"
	"github.com/BlameTheDNS/HassFleet/internal/enroll"
	"github.com/BlameTheDNS/HassFleet/internal/ha"
	"github.com/BlameTheDNS/HassFleet/internal/hatest"
)

// postRestore sends a backup to a HassFleet that is not set up yet.
func postRestore(t *testing.T, url, setupCode, password string, file []byte) (int, map[string]any) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"password": password, "file": base64.StdEncoding.EncodeToString(file)})
	req, _ := http.NewRequest("POST", url+"/api/setup/restore", bytes.NewReader(body))
	req.Header.Set("X-HassFleet", "1")
	req.Header.Set("X-Setup-Code", setupCode)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

// HassFleet moves to a new machine: the direct instance keeps its token and
// the connector connects again without a new key.
func TestSelfBackupAndRestore(t *testing.T) {
	m := newTestManager(t)
	fake := hatest.New(t)
	api := newAPI(t, m)
	direct := addDirect(t, m, api, "Kantoor", fake.URL)
	app, keyText := addInstance(t, m, "Thuis")
	key, _ := enroll.Decode(keyText)
	state := filepath.Join(t.TempDir(), "s.json")
	runConnector(t, &connector.Connector{Key: key, Client: ha.New(fake.URL, hatest.Token), Mode: "app", StatePath: state, Version: "test"})
	waitFor(t, "online", func() bool { return m.testView(app).Online })

	m.history.addUpdates(direct, time.Now(), 7)

	// The person needs a password and a second factor to download it.
	hash, _ := bcrypt.GenerateFromPassword([]byte("my-own-password"), bcrypt.MinCost)
	recovery := "ABCD-EFGH-JKMN"
	_ = m.store.Update(func(d *Data) error {
		d.Users[0].PasswordHash = string(hash)
		d.Users[0].TOTPSecret = m.store.seal("totp secret")
		d.Users[0].RecoveryHashes = []string{hashRecovery(recovery)}
		return nil
	})
	for body, want := range map[string]int{
		`{"backup_password":"short","password":"my-own-password","code":"` + recovery + `"}`:            400,
		`{"backup_password":"long enough","password":"wrong","code":"` + recovery + `"}`:                403,
		`{"backup_password":"long enough","password":"my-own-password","code":"ABCD-ABCD-ABCD"}`:        403,
		`{"backup_password":"long enough","password":"my-own-password","code":"` + recovery + ` nope"}`: 403,
	} {
		if code, _ := api.send("POST", "/api/self-backup", body); code != want {
			t.Fatalf("%s: %d, want %d", body, code, want)
		}
	}
	req, _ := http.NewRequest("POST", api.url+"/api/self-backup", strings.NewReader(`{"backup_password":"long enough","password":"my-own-password","code":"`+recovery+`"}`))
	req.Header.Set("X-HassFleet", "1")
	req.Header.Set("Cookie", api.cookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	file, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Disposition"), ".hfbackup") {
		t.Fatalf("download: %d %v", resp.StatusCode, resp.Header)
	}
	if !m.hasEvent("", "HassFleet's own backup downloaded") {
		t.Fatal("not in the activity log")
	}
	secret, _ := os.ReadFile(filepath.Join(m.cfg.DataDir, "secret.key"))
	for _, s := range [][]byte{secret, []byte("Kantoor"), []byte("PRIVATE KEY")} {
		if bytes.Contains(file, s) {
			t.Fatal("the backup is readable without its password")
		}
	}
	fp := m.identity.Load().fingerprint

	// A new HassFleet.
	n := newTestManager(t)
	srv := httptest.NewServer(n.Handler())
	t.Cleanup(srv.Close)
	napi := srv.URL
	control := ""
	n.store.View(func(d *Data) { control = d.PublicAddress })
	if n.identity.Load().fingerprint == fp {
		t.Fatal("same identity before the restore")
	}
	flipped := bytes.Clone(file)
	flipped[len(flipped)-1] ^= 1
	for _, c := range []struct {
		code, password string
		file           []byte
		status         int
		want           string
	}{
		{"WRONG", "long enough", file, 401, "setup code"},
		{n.setupCode, "wrong password", file, 400, "password of the backup is wrong"},
		{n.setupCode, "long enough", flipped, 400, "or the file is damaged"},
		{n.setupCode, "long enough", file[:30], 400, "not complete"},
		{n.setupCode, "long enough", []byte("PK zip"), 400, "not a HassFleet backup"},
		{n.setupCode, "long enough", []byte("HassFleet backup 2\nxxxxx"), 400, "newer HassFleet"},
	} {
		if status, out := postRestore(t, napi, c.code, c.password, c.file); status != c.status || !strings.Contains(out["error"].(string), c.want) {
			t.Fatalf("%q: %d %v", c.want, status, out)
		}
	}
	setup := n.setupCode
	status, out := postRestore(t, napi, setup, "long enough", file)
	if status != 200 || out["instances"] != 2.0 || out["connectors"] != 1.0 || out["people"] != 1.0 {
		t.Fatalf("restore: %d %v", status, out)
	}
	if status, _ := postRestore(t, napi, setup, "long enough", file); status != 401 {
		t.Fatalf("second restore: %d", status)
	}
	if n.identity.Load().fingerprint != fp || !n.hasEvent("", "HassFleet restored from its own backup") || !n.hasEvent("Kantoor", "Instance added") {
		t.Fatal("identity or activity not restored")
	}
	if d := openHistory(filepath.Join(n.cfg.DataDir, fileHistory)).get(direct).Days; len(d) != 1 || d[0].Updates != 7 || len(n.history.get(direct).Days) != 1 {
		t.Fatal("history not restored")
	}
	waitFor(t, "direct instance online with the stored token", func() bool { v := n.testView(direct); return v.Online && v.Status != nil })

	// The connector finds the new HassFleet at its address.
	_ = n.store.Update(func(d *Data) error {
		if d.SelfBackupAt == nil || time.Since(*d.SelfBackupAt) > time.Minute {
			t.Error("time of the backup not in it")
		}
		if s, err := n.store.open(d.Users[0].TOTPSecret); err != nil || s != "totp secret" {
			t.Errorf("second factor: %q %v", s, err)
		}
		return nil
	})
	key.Address = control
	runConnector(t, &connector.Connector{Key: key, Client: ha.New(fake.URL, hatest.Token), Mode: "app", StatePath: state, Version: "test"})
	waitFor(t, "connector online on the new HassFleet", func() bool { v := n.testView(app); return v.Online && v.Status != nil })

	// And everything is there after a restart.
	again, err := New(Config{DataDir: n.cfg.DataDir, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if again.setupCode != "" || again.identity.Load().fingerprint != fp || again.testView(direct).ID != direct {
		t.Fatal("not kept after a restart")
	}
}

func TestNewerVersion(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"0.11.0", "0.10.2", true}, {"0.10.0", "0.10.0", false}, {"0.9.1", "0.10.0", false}, {"1.0.0", "0.99.9", true}, {"dev", "0.1.0", false}, {"0.10.0", "dev", false}} {
		if newerVersion(c.a, c.b) != c.want {
			t.Errorf("%s newer than %s: %v", c.a, c.b, !c.want)
		}
	}
}

// A copy that would be removed right away is not made: the instance has only
// a backup that is older than the copies of deleted ones.
func TestAutoCopySkipsOldBackup(t *testing.T) {
	m := newTestManager(t)
	_ = m.store.Update(func(d *Data) error { d.KeepCopies = 1; return nil })
	in := Instance{ID: "x", Name: "Thuis", CopyBackups: true}
	m.copies["x"] = []Copy{{ID: "newer", Date: time.Now()}}
	l := &live{status: &ha.Status{Backup: ha.BackupInfo{Backups: []ha.BackupEntry{{ID: "old", Agent: "hassio.local", Date: time.Now().Add(-48 * time.Hour)}}}}}
	m.mu.Lock()
	m.autoCopy(in, l)
	m.mu.Unlock()
	if l.copying != "" {
		t.Fatal("copies a backup it would not keep")
	}
}
