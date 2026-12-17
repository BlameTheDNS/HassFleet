package manager

import (
	"path/filepath"
	"testing"

	"github.com/BlameTheDNS/HassFleet/internal/connector"
	"github.com/BlameTheDNS/HassFleet/internal/enroll"
	"github.com/BlameTheDNS/HassFleet/internal/ha"
	"github.com/BlameTheDNS/HassFleet/internal/hatest"
)

func TestCheckUpdatesThroughConnector(t *testing.T) {
	m := newTestManager(t)
	fake := hatest.New(t)
	id, keyText := addInstance(t, m, "Thuis")
	key, _ := enroll.Decode(keyText)
	c := &connector.Connector{Key: key, Client: ha.New(fake.URL, hatest.Token), Mode: "app", StatePath: filepath.Join(t.TempDir(), "s.json"), Version: "test"}
	runConnector(t, c)
	waitFor(t, "online", func() bool { return m.testView(id).Online })

	if err := m.checkUpdates(id); err != nil {
		t.Fatal(err)
	}
	if got := fake.Checks(); len(got) != 1 || got[0] != "entities" {
		t.Fatalf("checks = %v", got)
	}

	in, _, _ := m.findInstance(id)
	if err := m.skip(in, []string{"update.synology_drive_server_update"}); err != nil {
		t.Fatal(err)
	}
	if !fake.Skipped("update.synology_drive_server_update") {
		t.Fatal("skip did not reach Home Assistant")
	}
	if err := m.skip(in, []string{"light.kitchen"}); err == nil {
		t.Fatal("the connector skipped something that is not an update")
	}
}

// Looking for new versions needs no administrator: the update entities are
// refreshed and Home Assistant reloads the app store itself.
func TestCheckUpdatesNotAdmin(t *testing.T) {
	m := newTestManager(t)
	fake := hatest.New(t)
	id, keyText := addInstance(t, m, "Thuis")
	key, _ := enroll.Decode(keyText)
	c := &connector.Connector{Key: key, Client: ha.New(fake.URL, hatest.UserToken), Mode: "docker", StatePath: filepath.Join(t.TempDir(), "s.json"), Version: "test"}
	runConnector(t, c)
	waitFor(t, "online", func() bool { return m.testView(id).Online })

	if err := m.checkUpdates(id); err != nil {
		t.Fatal(err)
	}
	if got := fake.Checks(); len(got) != 1 || got[0] != "entities" {
		t.Fatalf("checks = %v", got)
	}
}

func TestConnectorBehind(t *testing.T) {
	upd := func(latest string) *ha.Status {
		return &ha.Status{Updates: []ha.Update{{EntityID: "update.hassfleet_connector_update", Latest: latest}}}
	}
	cases := []struct {
		mode, conn, mgr string
		st              *ha.Status
		want            bool
	}{
		{"app", "0.2.0", "0.6.0", upd("0.3.0"), true}, // store is stale
		{"app", "0.2.0", "0.6.0", upd("0.6.0"), false},
		{"app", "0.2.0", "0.6.0", &ha.Status{}, true},
		{"app", "0.6.0", "0.6.0", &ha.Status{}, false},
		{"docker", "0.2.0", "0.6.0", &ha.Status{}, false},
		{"app", "0.2.0", "dev", &ha.Status{}, false},
		{"app", "0.2.0", "0.10.0", upd("0.9.0"), true},
	}
	for _, c := range cases {
		if got := connectorBehind(c.mode, c.conn, c.mgr, c.st); got != c.want {
			t.Errorf("connectorBehind(%s, %s, %s) = %v", c.mode, c.conn, c.mgr, got)
		}
	}
}
