package manager

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MiranoVerhoef/HassFleet/internal/connector"
	"github.com/MiranoVerhoef/HassFleet/internal/enroll"
	"github.com/MiranoVerhoef/HassFleet/internal/ha"
	"github.com/MiranoVerhoef/HassFleet/internal/hatest"
)

func fastRestarts(t *testing.T) {
	poll, minDown, wait := restartPoll, restartMinDown, restartWait
	restartPoll, restartMinDown = 100*time.Millisecond, 3*time.Second
	restartWait = map[string]time.Duration{ha.RestartCore: 8 * time.Second, ha.RestartSafeMode: 8 * time.Second, ha.RestartHost: 8 * time.Second}
	t.Cleanup(func() { restartPoll, restartMinDown, restartWait = poll, minDown, wait })
}

// hasEvent reports whether an event text starts with prefix.
func (m *Manager) hasEvent(instance, prefix string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.events {
		if e.Instance == instance && strings.HasPrefix(e.Text, prefix) {
			return true
		}
	}
	return false
}

type apiClient struct {
	t      *testing.T
	url    string
	cookie string
}

func (c apiClient) send(method, path, body string) (int, map[string]any) {
	c.t.Helper()
	req, _ := http.NewRequest(method, c.url+path, strings.NewReader(body))
	req.Header.Set("X-HassFleet", "1")
	req.Header.Set("Cookie", c.cookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func newAPI(t *testing.T, m *Manager) apiClient {
	srv := httptest.NewServer(m.Handler())
	t.Cleanup(srv.Close)
	return apiClient{t, srv.URL, signedIn(t, m)}
}

func addDirect(t *testing.T, m *Manager, api apiClient, name, url string) string {
	t.Helper()
	code, out := api.send("POST", "/api/instances", `{"name":"`+name+`","mode":"direct","url":"`+url+`","token":"`+hatest.Token+`"}`)
	if code != 200 {
		t.Fatalf("add %s: %d %v", name, code, out)
	}
	id := out["id"].(string)
	waitFor(t, name+" online", func() bool { v := m.testView(id); return v.Online && v.Status != nil })
	return id
}

func TestRestartDirect(t *testing.T) {
	fastRestarts(t)
	m := newTestManager(t)
	fake := hatest.New(t)
	fake.SetDowntime(time.Second)
	api := newAPI(t, m)
	id := addDirect(t, m, api, "Kantoor", fake.URL)

	if code, _ := api.send("POST", "/api/instances/"+id+"/restart", `{"kind":"reboot_everything"}`); code != 400 {
		t.Fatalf("unknown kind accepted: %d", code)
	}

	// A configuration that is not valid: Home Assistant refuses, and so
	// does HassFleet before a reboot.
	fake.SetBadConfig(true)
	for _, kind := range []string{"core", "host"} {
		if code, out := api.send("POST", "/api/instances/"+id+"/restart", `{"kind":"`+kind+`"}`); code != 400 || !strings.Contains(out["error"].(string), "not valid") {
			t.Fatalf("%s with a bad configuration: %d %v", kind, code, out)
		}
	}
	if v := m.testView(id); v.Restarting != nil {
		t.Fatal("still marked as restarting after a refusal")
	}
	fake.SetBadConfig(false)

	if code, out := api.send("POST", "/api/instances/"+id+"/restart", `{"kind":"core"}`); code != 200 {
		t.Fatalf("restart: %d %v", code, out)
	}
	if v := m.testView(id); v.Restarting == nil || v.Restarting.Kind != "core" {
		t.Fatalf("restarting = %+v", v.Restarting)
	}
	if code, _ := api.send("POST", "/api/instances/"+id+"/restart", `{"kind":"core"}`); code != 400 {
		t.Fatal("a second restart was accepted while the first runs")
	}
	waitFor(t, "back", func() bool { return m.hasEvent("Kantoor", "Home Assistant restarted, back after") })
	if got := fake.Restarts(); len(got) != 1 || got[0] != "core" {
		t.Fatalf("restarts = %v", got)
	}
	if v := m.testView(id); v.Restarting != nil || !v.Online {
		t.Fatalf("after: restarting %+v, online %v", v.Restarting, v.Online)
	}
}

func TestRestartThroughConnector(t *testing.T) {
	fastRestarts(t)
	m := newTestManager(t)
	fake := hatest.New(t)
	fake.SetDowntime(time.Second)
	id, keyText := addInstance(t, m, "Thuis")
	key, _ := enroll.Decode(keyText)
	runConnector(t, &connector.Connector{Key: key, Client: ha.New(fake.URL, hatest.Token), Mode: "app", StatePath: filepath.Join(t.TempDir(), "s.json"), Version: "test"})
	waitFor(t, "online", func() bool { v := m.testView(id); return v.Online && v.Status != nil })

	in, _, _ := m.findInstance(id)
	if err := m.startRestart(in, ha.RestartHost); err != nil {
		t.Fatal(err)
	}
	if !m.waitRestart(in, ha.RestartHost) {
		t.Fatal("not back")
	}
	if got := fake.Restarts(); len(got) != 1 || got[0] != "host" {
		t.Fatalf("restarts = %v", got)
	}
	if !m.hasEvent("Thuis", "Machine rebooted, back after") {
		t.Fatal("no event")
	}
}

// Several instances restart one after another, never at the same time.
func TestRestartOneByOne(t *testing.T) {
	fastRestarts(t)
	m := newTestManager(t)
	api := newAPI(t, m)
	a, b := hatest.New(t), hatest.New(t)
	a.SetDowntime(time.Second)
	b.SetDowntime(time.Second)
	ida := addDirect(t, m, api, "Een", a.URL)
	idb := addDirect(t, m, api, "Twee", b.URL)

	if code, out := api.send("POST", "/api/restart", `{"kind":"safe_mode","ids":["`+ida+`","`+idb+`"]}`); code != 200 {
		t.Fatalf("restart many: %d %v", code, out)
	}
	if v := m.testView(idb); v.Restarting == nil || !v.Restarting.Queued {
		t.Fatalf("second instance not waiting for its turn: %+v", v.Restarting)
	}
	waitFor(t, "first back", func() bool { return m.hasEvent("Een", "Home Assistant restarted in safe mode, back after") })
	waitFor(t, "second back", func() bool { return m.hasEvent("Twee", "Home Assistant restarted in safe mode, back after") })
	if len(a.Restarts()) != 1 || len(b.Restarts()) != 1 || b.Restarts()[0] != "safe_mode" {
		t.Fatalf("restarts: %v %v", a.Restarts(), b.Restarts())
	}

	// A failure stops the rest.
	a.SetBadConfig(true)
	if code, _ := api.send("POST", "/api/restart", `{"kind":"core","ids":["`+ida+`","`+idb+`"]}`); code != 200 {
		t.Fatal("restart many refused")
	}
	waitFor(t, "stopped", func() bool { return m.hasEvent("", "Stopped restarting one by one after Een") })
	if len(b.Restarts()) != 1 {
		t.Fatal("the second instance restarted after the first failed")
	}
	if v := m.testView(idb); v.Restarting != nil {
		t.Fatalf("second instance still queued: %+v", v.Restarting)
	}
}

// An instance that does not come back is reported, and is no longer shown
// as restarting.
func TestRestartNotBack(t *testing.T) {
	fastRestarts(t)
	restartWait = map[string]time.Duration{ha.RestartCore: 2 * time.Second}
	m := newTestManager(t)
	fake := hatest.New(t)
	fake.SetDowntime(time.Minute)
	api := newAPI(t, m)
	id := addDirect(t, m, api, "Zolder", fake.URL)
	if code, out := api.send("POST", "/api/instances/"+id+"/restart", `{"kind":"core"}`); code != 200 {
		t.Fatalf("restart: %d %v", code, out)
	}
	waitFor(t, "reported", func() bool { return m.hasEvent("Zolder", "Still not back 2 seconds after restarting Home Assistant") })
	if v := m.testView(id); v.Restarting != nil {
		t.Fatalf("still restarting: %+v", v.Restarting)
	}
}
