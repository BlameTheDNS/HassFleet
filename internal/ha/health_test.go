package ha_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/BlameTheDNS/HassFleet/internal/ha"
	"github.com/BlameTheDNS/HassFleet/internal/hatest"
)

func TestHealthAndLog(t *testing.T) {
	srv := hatest.New(t)
	c := ha.New(srv.URL, hatest.Token)
	c.SupervisorURL = srv.URL + "/sv"
	st, err := c.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	h := st.Health
	if h == nil {
		t.Fatal("no health")
	}
	if h.Stats == nil || h.Stats.CPUPercent != 4.2 || h.Stats.MemoryUsed < 1228 || h.Stats.MemoryUsed > 1229 {
		t.Fatalf("stats: %+v", h.Stats)
	}
	// The lamp and the attic thermostat are down; the hall sensor still
	// sends its humidity.
	if len(h.Unavailable) != 2 || h.Unavailable[0].Name != "Thermostaat zolder" || h.Unavailable[0].Integration != "Z-Wave" ||
		h.Unavailable[1].Name != "Woonkamer lamp" || h.Unavailable[1].Integration != "Zigbee Home Automation" {
		t.Fatalf("unavailable: %+v", h.Unavailable)
	}
	if since := time.Since(h.Unavailable[1].Since); since < 48*time.Hour || since > 50*time.Hour {
		t.Fatalf("since: %v", since)
	}
	if len(h.LowBattery) != 2 || h.LowBattery[0].Name != "Rookmelder hal" || h.LowBattery[0].Level != -1 ||
		h.LowBattery[1].Name != "Voordeur sensor" || h.LowBattery[1].Level != 8 {
		t.Fatalf("batteries: %+v", h.LowBattery)
	}

	lg := st.Log
	if lg == nil || lg.Errors != 2 || lg.Warnings != 2 || len(lg.Recent) != 3 {
		t.Fatalf("log: %+v", lg)
	}
	if lg.Recent[0].Level != "ERROR" || !strings.Contains(lg.Recent[0].Message, "SolarEdge") || lg.Recent[2].Level != "WARNING" || lg.Recent[0].Exception != "" {
		t.Fatalf("recent: %+v", lg.Recent)
	}
	all, err := c.Logs(context.Background())
	if err != nil || len(all) != 4 || !strings.Contains(all[1].Exception, "ValueError") {
		t.Fatalf("logs: %v %+v", err, all)
	}

	b := st.Backup
	if b.Count != 2 || len(b.Backups) != 2 || b.Backups[0].ID != "b" || b.Backups[0].Agent != "hassio.local" || b.Backups[0].Size != int64(len(hatest.BackupContent("b"))) ||
		!b.Backups[0].Protected || !b.Backups[0].Automatic || b.Busy {
		t.Fatalf("backups: %+v", b)
	}
}

func TestBackupNowAndDownload(t *testing.T) {
	hatest.BackupTime = 200 * time.Millisecond
	srv := hatest.New(t)
	c := ha.New(srv.URL, hatest.Token)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	e, err := c.Backup(ctx, ha.BackupCore)
	if err != nil {
		t.Fatal(err)
	}
	want := hatest.BackupContent("new3")
	if e.ID != "new3" || e.Agent != "hassio.local" || e.Size != int64(len(want)) {
		t.Fatalf("backup: %+v", e)
	}
	var buf bytes.Buffer
	n, err := c.DownloadBackup(ctx, e.ID, e.Agent, &buf)
	if err != nil || n != int64(len(want)) || !bytes.Equal(buf.Bytes(), want) {
		t.Fatalf("download: %d %v", n, err)
	}
	if _, err := c.DownloadBackup(ctx, "../x", "hassio.local", &buf); err == nil {
		t.Fatal("bad id accepted")
	}

	srv.FailNextBackup("upload_failed")
	if _, err := c.Backup(ctx, ha.BackupAuto); err == nil || !strings.Contains(err.Error(), "upload failed") {
		t.Fatalf("failure: %v", err)
	}
	if _, err := ha.New(srv.URL, hatest.UserToken).Backup(ctx, ha.BackupAuto); err == nil || !strings.Contains(err.Error(), "administrator") {
		t.Fatalf("non-admin: %v", err)
	}
}
