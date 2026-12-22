package manager

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/BlameTheDNS/HassFleet/internal/connector"
	"github.com/BlameTheDNS/HassFleet/internal/enroll"
	"github.com/BlameTheDNS/HassFleet/internal/ha"
	"github.com/BlameTheDNS/HassFleet/internal/hatest"
)

func fastBackups(t *testing.T) {
	poll, took := ha.BackupPoll, hatest.BackupTime
	ha.BackupPoll, hatest.BackupTime = 100*time.Millisecond, 300*time.Millisecond
	t.Cleanup(func() { ha.BackupPoll, hatest.BackupTime = poll, took })
}

// get fetches a path and returns the status and the body.
func (c apiClient) get(path string) (int, []byte) {
	c.t.Helper()
	req, _ := http.NewRequest("GET", c.url+path, nil)
	req.Header.Set("X-HassFleet", "1")
	req.Header.Set("Cookie", c.cookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, body
}

func TestBackupNowWithCopy(t *testing.T) {
	fastBackups(t)
	m := newTestManager(t)
	fake := hatest.New(t)
	api := newAPI(t, m)
	id := addDirect(t, m, api, "Kantoor", fake.URL)

	if code, _ := api.send("POST", "/api/instances/"+id+"/backup", `{"kind":"nope"}`); code != 400 {
		t.Fatal("unknown kind accepted")
	}
	if code, out := api.send("POST", "/api/instances/"+id+"/backup", `{"kind":"core","copy":true}`); code != 200 {
		t.Fatalf("backup: %d %v", code, out)
	}
	if v := m.testView(id); v.BackingUp == nil || v.BackingUp.Kind != "core" || !v.BackingUp.Copy {
		t.Fatalf("backing up = %+v", v.BackingUp)
	}
	if code, _ := api.send("POST", "/api/instances/"+id+"/backup", `{"kind":"core"}`); code != 400 {
		t.Fatal("a second backup was accepted while the first runs")
	}
	waitFor(t, "copied and done", func() bool {
		return m.hasEvent("Kantoor", "Backup copied to HassFleet") && m.testView(id).BackingUp == nil
	})
	if !m.hasEvent("Kantoor", "Backup made in ") {
		t.Fatal("no event for the backup")
	}
	v := m.testView(id)
	if v.BackingUp != nil || len(v.Copies) != 1 || v.Copies[0].ID != "new3" || v.Copies[0].Size != int64(len(hatest.BackupContent("new3"))) || v.Copies[0].Problem != "" || v.Copies[0].CheckedAt.IsZero() || !v.CopiesAllowed {
		t.Fatalf("after: %+v %+v", v.BackingUp, v.Copies)
	}
	code, body := api.get("/api/instances/" + id + "/copies/new3")
	if code != 200 || !bytes.Equal(body, hatest.BackupContent("new3")) {
		t.Fatalf("download: %d, %d bytes", code, len(body))
	}
	if code, _ := api.get("/api/instances/" + id + "/copies/other"); code != 404 {
		t.Fatalf("unknown copy: %d", code)
	}

	// The copies survive a restart of HassFleet.
	m.loadCopies()
	if len(m.copiesOf(id)) != 1 {
		t.Fatal("copies not found on disk")
	}
	// Removing the instance removes its copies.
	if code, _ := api.send("DELETE", "/api/instances/"+id, ""); code != 200 {
		t.Fatal("remove failed")
	}
	if _, err := os.Stat(m.copyDir(id)); !os.IsNotExist(err) {
		t.Fatalf("copies left behind: %v", err)
	}
}

func TestBackupFails(t *testing.T) {
	fastBackups(t)
	m := newTestManager(t)
	fake := hatest.New(t)
	api := newAPI(t, m)
	id := addDirect(t, m, api, "Zolder", fake.URL)
	fake.FailNextBackup("upload_failed")
	if code, _ := api.send("POST", "/api/instances/"+id+"/backup", `{"kind":"auto"}`); code != 200 {
		t.Fatal("refused")
	}
	waitFor(t, "failure reported", func() bool { return m.hasEvent("Zolder", "Backup not made: the backup failed: upload failed") })
	if v := m.testView(id); v.BackingUp != nil {
		t.Fatalf("still backing up: %+v", v.BackingUp)
	}
}

// Through a connector: copies only when its owner allows them, and the
// newest existing backup is copied as soon as copies are switched on.
func TestBackupCopiesThroughConnector(t *testing.T) {
	fastBackups(t)
	for _, allow := range []bool{false, true} {
		m := newTestManager(t)
		fake := hatest.New(t)
		api := newAPI(t, m)
		id, keyText := addInstance(t, m, "Thuis")
		key, _ := enroll.Decode(keyText)
		runConnector(t, &connector.Connector{Key: key, Client: ha.New(fake.URL, hatest.Token), Mode: "app",
			StatePath: filepath.Join(t.TempDir(), "s.json"), Version: "test", AllowBackupCopies: allow})
		waitFor(t, "online", func() bool { v := m.testView(id); return v.Online && v.Status != nil })
		if v := m.testView(id); v.CopiesAllowed != allow {
			t.Fatalf("copies allowed = %v", v.CopiesAllowed)
		}
		if code, out := api.send("PUT", "/api/instances/"+id+"/copy-backups", `{"on":true}`); code != 200 {
			t.Fatalf("switch on: %d %v", code, out)
		}
		if !allow {
			waitFor(t, "refusal", func() bool {
				return m.hasEvent("Thuis", "Backup copy failed: copying backups is switched off on Thuis")
			})
			continue
		}
		waitFor(t, "copied", func() bool { return m.hasEvent("Thuis", "Backup copied to HassFleet: Automatic backup 2026.11.3") })
		raw, err := os.ReadFile(filepath.Join(m.copyDir(id), "b.tar"))
		if err != nil || !bytes.Equal(raw, hatest.BackupContent("b")) {
			t.Fatalf("copy: %v, %d bytes", err, len(raw))
		}
		if c := m.copiesOf(id); len(c) != 1 || !c[0].Protected || !c[0].Automatic {
			t.Fatalf("copies: %+v", c)
		}
		// The next status does not copy it again.
		m.refresh(id)
		time.Sleep(200 * time.Millisecond)
		if got := fake.Downloads(); len(got) != 1 {
			t.Fatalf("downloads = %v", got)
		}

		// The log, read through the connector.
		code, body := api.get("/api/instances/" + id + "/logs")
		var logs []ha.LogEntry
		if code != 200 || json.Unmarshal(body, &logs) != nil || len(logs) != 4 || logs[0].Level != "ERROR" {
			t.Fatalf("logs: %d %s", code, body)
		}
		// A backup made through the connector.
		if code, out := api.send("POST", "/api/backup", `{"kind":"auto","ids":["`+id+`"]}`); code != 200 {
			t.Fatalf("backup: %d %v", code, out)
		}
		waitFor(t, "made", func() bool { return m.hasEvent("Thuis", "Backup made in ") })
		// It keeps copies on, so the new one is copied too; three are kept.
		waitFor(t, "copied again", func() bool { return len(m.copiesOf(id)) == 2 })
	}
}

func TestKeepCopies(t *testing.T) {
	m := newTestManager(t)
	dir := m.copyDir("x")
	_ = os.MkdirAll(dir, 0o700)
	for i, n := range []string{"a", "b", "c"} {
		c := Copy{ID: n, Date: time.Date(2026, 12, 1+i, 3, 0, 0, 0, time.UTC), Size: 1}
		raw, _ := json.Marshal(c)
		_ = os.WriteFile(filepath.Join(dir, n+".json"), raw, 0o600)
		_ = os.WriteFile(filepath.Join(dir, n+".tar"), []byte("x"), 0o600)
	}
	_ = os.WriteFile(filepath.Join(dir, "d.tar.part"), []byte("x"), 0o600)
	m.loadCopies()
	if c := m.copiesOf("x"); len(c) != 3 || c[0].ID != "c" {
		t.Fatalf("loaded: %+v", c)
	}
	if _, err := os.Stat(filepath.Join(dir, "d.tar.part")); !os.IsNotExist(err) {
		t.Fatal("partial download kept")
	}
	m.pruneCopies(1)
	if c := m.copiesOf("x"); len(c) != 1 || c[0].ID != "c" {
		t.Fatalf("kept: %+v", c)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.tar")); !os.IsNotExist(err) {
		t.Fatal("old copy not removed")
	}
}

func TestHealthChanges(t *testing.T) {
	st := func(used float64, low ...ha.Battery) *ha.Status {
		return &ha.Status{Host: &ha.HostInfo{DiskTotal: 100, DiskUsed: used}, Health: &ha.Health{LowBattery: append([]ha.Battery{}, low...)}}
	}
	ev := healthChanges(st(80), st(93, ha.Battery{Name: "Voordeur", Level: 8}, ha.Battery{Name: "Rookmelder", Level: -1}), "Thuis", "i1")
	if len(ev) != 2 || !strings.HasPrefix(ev[0].Text, "Disk almost full: 93% used, 7.0 GB free") ||
		ev[1].Text != "Battery low: Voordeur (8%) and Rookmelder" || ev[0].Kind != kindHealth {
		t.Fatalf("events: %+v", ev)
	}
	if ev := healthChanges(st(93, ha.Battery{Name: "Voordeur", Level: 8}), st(94, ha.Battery{Name: "Voordeur", Level: 7}), "Thuis", "i1"); len(ev) != 0 {
		t.Fatalf("repeated: %+v", ev)
	}
	if ev := healthChanges(st(93), st(70), "Thuis", "i1"); len(ev) != 1 || ev[0].Text != "Disk has room again: 70% used" {
		t.Fatalf("room: %+v", ev)
	}
	// The first status after a start only sets the baseline.
	if ev := healthChanges(nil, st(95, ha.Battery{Name: "Voordeur", Level: 8}), "Thuis", "i1"); len(ev) != 0 {
		t.Fatalf("baseline: %+v", ev)
	}
}
