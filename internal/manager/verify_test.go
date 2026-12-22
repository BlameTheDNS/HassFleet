package manager

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/BlameTheDNS/HassFleet/internal/hatest"
)

type tarFile struct {
	name    string
	content []byte
}

func makeTar(files ...tarFile) []byte {
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, f := range files {
		_ = w.WriteHeader(&tar.Header{Name: f.name, Mode: 0o644, Size: int64(len(f.content)), Typeflag: tar.TypeReg})
		_, _ = w.Write(f.content)
	}
	_ = w.Close()
	return buf.Bytes()
}

func gz(s string) []byte {
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	_, _ = w.Write([]byte(s))
	_ = w.Close()
	return buf.Bytes()
}

func TestCheckBackup(t *testing.T) {
	index := func(s string) tarFile { return tarFile{"./backup.json", []byte(s)} }
	ha := index(`{"homeassistant":{"version":"2026.12.1"},"addons":[],"folders":[]}`)
	long := strings.Repeat("home assistant ", 200)
	v2 := func(plain, extra int) []byte {
		b := hatest.SecureTar(make([]byte, plain))[:32]
		b[9] = 2
		return append(b, make([]byte, 16+plain+16-plain%16+extra)...)
	}
	flip := gz(long)
	flip[len(flip)-6] ^= 1 // the checksum
	big := hatest.SecureTar(make([]byte, 3<<20+5))

	for name, c := range map[string]struct {
		raw  []byte
		want string
	}{
		"encrypted":      {hatest.BackupContent("b"), ""},
		"not encrypted":  {hatest.BackupContent("a"), ""},
		"home assistant": {makeTar(ha, tarFile{"homeassistant.tar.gz", gz(long)}), ""},
		"padded gzip":    {makeTar(ha, tarFile{"homeassistant.tar.gz", append(gz(long), make([]byte, 700)...)}), ""},
		"not compressed": {makeTar(ha, tarFile{"homeassistant.tar", makeTar(ha)}), ""},
		"v2":             {makeTar(ha, tarFile{"homeassistant.tar.gz", v2(1000, 0)}), ""},
		"v3 large":       {makeTar(ha, tarFile{"homeassistant.tar.gz", big}), ""},
		"legacy":         {makeTar(ha, tarFile{"homeassistant.tar.gz", bytes.Repeat([]byte{7}, 160)}), ""},
		"unknown extra":  {makeTar(ha, tarFile{"homeassistant.tar.gz", gz(long)}, tarFile{"note.txt", nil}), ""},
		"no home assistant": {makeTar(index(`{"homeassistant":null,"addons":[{"slug":"core_ssh","name":"Terminal"}]}`),
			tarFile{"core_ssh.tar.gz", gz(long)}), ""},
		"renamed folder": {makeTar(index(`{"folders":["addons/local","ssl","homeassistant"]}`),
			tarFile{"apps_local.tar.gz", gz("x")}, tarFile{"ssl.tar.gz", gz("x")}), ""},

		"empty file":    {nil, "its list of contents (backup.json) is missing"},
		"web page":      {bytes.Repeat([]byte("<html>not found</html>"), 60), "it is not a Home Assistant backup"},
		"no index":      {makeTar(tarFile{"homeassistant.tar.gz", gz(long)}), "its list of contents (backup.json) is missing"},
		"broken index":  {makeTar(index(`{"homeassistant":`)), "its list of contents (backup.json) is unreadable"},
		"part missing":  {makeTar(ha), "Home Assistant is missing from it"},
		"parts missing": {makeTar(index(`{"homeassistant":{"version":"1"},"addons":[{"slug":"a","name":"Mosquitto"}],"folders":["media"]}`)), "Home Assistant, Mosquitto and the media folder are missing from it"},
		"part empty":    {makeTar(ha, tarFile{"homeassistant.tar.gz", nil}), "Home Assistant is empty"},
		"part damaged":  {makeTar(ha, tarFile{"homeassistant.tar.gz", flip}), "Home Assistant is damaged"},
		"part cut off":  {makeTar(ha, tarFile{"homeassistant.tar.gz", gz(long)[:30]}), "Home Assistant is damaged"},
		"v2 cut off":    {makeTar(ha, tarFile{"homeassistant.tar.gz", v2(1000, -1)}), "Home Assistant is not complete"},
		"v3 cut off":    {makeTar(ha, tarFile{"homeassistant.tar.gz", big[:len(big)-1]}), "Home Assistant is not complete"},
		"file cut off":  {makeTar(ha, tarFile{"homeassistant.tar.gz", big})[:2<<20], "the file is cut off or unreadable"},
	} {
		err := checkBackup(bytes.NewReader(c.raw))
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// Cutting a backup off anywhere is noticed, except in the padding after the
// last part and the empty blocks that end the archive.
func TestCheckBackupCutAnywhere(t *testing.T) {
	for _, id := range []string{"a", "b"} {
		raw := hatest.BackupContent(id)
		for n := 0; n <= len(raw)-1024-512; n += 97 {
			if checkBackup(bytes.NewReader(raw[:n])) == nil {
				t.Fatalf("%s cut off at %d of %d passes", id, n, len(raw))
			}
		}
	}
}

func TestDamagedCopy(t *testing.T) {
	fastBackups(t)
	m := newTestManager(t)
	fake := hatest.New(t)
	api := newAPI(t, m)
	id := addDirect(t, m, api, "Kantoor", fake.URL)
	fake.SetDamaged(true)
	if code, out := api.send("POST", "/api/instances/"+id+"/backup", `{"kind":"auto","copy":true}`); code != 200 {
		t.Fatalf("backup: %d %v", code, out)
	}
	waitFor(t, "damage reported", func() bool { return m.hasEvent("Kantoor", "Backup copy damaged (") })
	if m.hasEvent("Kantoor", "Backup copied") {
		t.Fatal("a damaged copy is also reported as copied")
	}
	c := m.copiesOf(id)
	if len(c) != 1 || c[0].Problem != "Zigbee2MQTT is missing from it" || c[0].SHA256 == "" {
		t.Fatalf("copies: %+v", c)
	}
}

func TestRecheckCopies(t *testing.T) {
	m := newTestManager(t)
	dir := m.copyDir("x")
	_ = os.MkdirAll(dir, 0o700)
	write := func(c Copy, content []byte) {
		raw, _ := json.Marshal(c)
		_ = os.WriteFile(filepath.Join(dir, c.ID+".json"), raw, 0o600)
		_ = os.WriteFile(filepath.Join(dir, c.ID+".tar"), content, 0o600)
	}
	day := func(n int) time.Time { return time.Date(2026, 12, n, 3, 0, 0, 0, time.UTC) }
	good := hatest.BackupContent("b")
	// From 0.9.0: never checked.
	write(Copy{ID: "old", Date: day(1), CopiedAt: day(1)}, good)
	write(Copy{ID: "cut", Date: day(2), CopiedAt: day(2)}, good[:4000])
	m.loadCopies()
	m.checkCopies()
	c := m.copiesOf("x")
	if c[0].Problem != "the media folder is missing from it" || c[1].Problem != "" || c[1].SHA256 == "" || time.Since(c[1].CheckedAt) > time.Minute {
		t.Fatalf("first check: %+v", c)
	}
	events := func() (n int) {
		m.mu.Lock()
		defer m.mu.Unlock()
		for _, e := range m.events {
			if strings.HasPrefix(e.Text, "Backup copy damaged") && e.Kind == kindBackup {
				n++
			}
		}
		return n
	}
	if events() != 1 {
		t.Fatalf("%d events", events())
	}

	// A week later one byte changed on the disk. The other copy is still
	// damaged, which is not reported again.
	age := func() {
		m.mu.Lock()
		for i := range m.copies["x"] {
			m.copies["x"][i].CheckedAt = time.Now().Add(-8 * 24 * time.Hour)
		}
		m.mu.Unlock()
	}
	bad := bytes.Clone(good)
	bad[3000] ^= 1
	_ = os.WriteFile(filepath.Join(dir, "old.tar"), bad, 0o600)
	m.checkCopies()
	if m.copiesOf("x")[1].Problem != "" {
		t.Fatal("checked again within a week")
	}
	age()
	m.checkCopies()
	if c := m.copiesOf("x"); c[1].Problem != "the file changed on the disk of HassFleet" || events() != 2 {
		t.Fatalf("second check: %+v, %d events", c, events())
	}
	// The results are kept on disk.
	m.loadCopies()
	if c := m.copiesOf("x"); c[1].Problem == "" || c[1].CheckedAt.IsZero() {
		t.Fatalf("not stored: %+v", c)
	}
	// A file that reads well again is no longer damaged.
	_ = os.WriteFile(filepath.Join(dir, "old.tar"), good, 0o600)
	age()
	m.checkCopies()
	if c := m.copiesOf("x"); c[1].Problem != "" {
		t.Fatalf("third check: %+v", c)
	}
	_ = os.Remove(filepath.Join(dir, "old.tar"))
	age()
	m.checkCopies()
	if c := m.copiesOf("x"); !strings.HasPrefix(c[1].Problem, "HassFleet cannot read the file: ") {
		t.Fatalf("missing file: %+v", c)
	}
}

func TestSplitCopies(t *testing.T) {
	list := []Copy{{ID: "1", Problem: "x"}, {ID: "2"}, {ID: "3", Problem: "x"}, {ID: "4", Problem: "x"}, {ID: "5"}, {ID: "6"}, {ID: "7", Problem: "x"}}
	ids := func(l []Copy) (s string) {
		for _, c := range l {
			s += c.ID
		}
		return s
	}
	kept, drop := splitCopies(list, 2)
	if ids(kept) != "1235" || ids(drop) != "467" {
		t.Fatalf("kept %s, dropped %s", ids(kept), ids(drop))
	}
}
