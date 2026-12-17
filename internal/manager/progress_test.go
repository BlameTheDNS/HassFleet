package manager

import (
	"testing"
	"time"

	"github.com/BlameTheDNS/HassFleet/internal/ha"
)

func TestUpdateProgress(t *testing.T) {
	start := time.Now()
	z2m := ha.Update{EntityID: "update.z2m", Title: "Zigbee2MQTT", Installed: "2.6.1", Latest: "2.7.0"}
	conn := ha.Update{EntityID: "update.hassfleet_connector_update", Title: "HassFleet Connector", Installed: "0.3.0", Latest: "0.4.0"}
	l := &live{updating: start, updFrom: map[string]ha.Update{z2m.EntityID: z2m, conn.EntityID: conn}}
	st := func(us ...ha.Update) *ha.Status { return &ha.Status{Updates: us} }

	if done, _, _ := l.updateProgress(st(), start.Add(5*time.Second)); done {
		t.Fatal("done before the grace period")
	}
	busy := z2m
	busy.InProgress = true
	if done, _, _ := l.updateProgress(st(busy, conn), start.Add(time.Minute)); done {
		t.Fatal("done while an update is in progress")
	}
	// The connector update is gone (installed), Z2M still at the old version:
	// two more checks before giving up on it.
	for i := 0; i < 2; i++ {
		if done, _, _ := l.updateProgress(st(z2m), start.Add(2*time.Minute)); done {
			t.Fatalf("gave up after %d checks", i)
		}
	}
	done, ok, failed := l.updateProgress(st(z2m), start.Add(3*time.Minute))
	if !done || len(ok) != 1 || ok[0] != "HassFleet Connector 0.4.0" || len(failed) != 1 || failed[0] != "Zigbee2MQTT (still 2.6.1)" {
		t.Fatalf("done=%v ok=%v failed=%v", done, ok, failed)
	}

	// Everything installed: done at the first check.
	l = &live{updating: start, updFrom: map[string]ha.Update{z2m.EntityID: z2m}}
	if done, ok, _ := l.updateProgress(st(), start.Add(30*time.Second)); !done || len(ok) != 1 {
		t.Fatalf("finished update not seen: %v %v", done, ok)
	}
}

func TestFailedChanges(t *testing.T) {
	se := ha.FailedEntry{EntryID: "e1", Title: "SolarEdge", State: "setup_retry"}
	if b, f := failedChanges(nil, &ha.Status{FailedEntries: []ha.FailedEntry{se}}); b != nil || f != nil {
		t.Fatal("first status should only set the baseline")
	}
	old := &ha.Status{FailedEntries: []ha.FailedEntry{}}
	cur := &ha.Status{FailedEntries: []ha.FailedEntry{se}}
	if b, _ := failedChanges(old, cur); len(b) != 1 {
		t.Fatal("new failure not reported")
	}
	if _, f := failedChanges(cur, old); len(f) != 1 {
		t.Fatal("recovery not reported")
	}
	// An older connector that does not report entries says nothing.
	if b, f := failedChanges(cur, &ha.Status{}); b != nil || f != nil {
		t.Fatal("unknown state treated as change")
	}
}
