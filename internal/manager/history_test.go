package manager

import (
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/BlameTheDNS/HassFleet/internal/ha"
	"github.com/BlameTheDNS/HassFleet/internal/hatest"
)

func amsterdam(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Skip("no time zone data")
	}
	return loc
}

func statusOf(disk, mem float64) *ha.Status {
	return &ha.Status{Host: &ha.HostInfo{DiskTotal: 100, DiskUsed: disk}, Health: &ha.Health{Stats: &ha.CoreStats{MemoryPercent: mem, CPUPercent: 130}}}
}

func TestHistoryBuckets(t *testing.T) {
	loc := amsterdam(t)
	path := filepath.Join(t.TempDir(), "history.json")
	h := openHistory(path)
	now := time.Date(2026, 12, 21, 23, 50, 0, 0, loc)
	h.addStatus("x", now, statusOf(80, 50))
	h.addStatus("x", now.Add(5*time.Minute), statusOf(81, 60))
	h.addOnline("x", now.Add(5*time.Minute), true, 30*time.Second)
	h.addOnline("x", now.Add(20*time.Minute), false, 30*time.Second)
	h.addUpdates("x", now.Add(20*time.Minute), 2)
	h.addStatus("x", now, &ha.Status{}) // knows nothing
	h.save()

	s := openHistory(path).get("x")
	if len(s.Hours) != 2 || len(s.Days) != 2 {
		t.Fatalf("%+v", s)
	}
	d := s.Days[0]
	if time.Unix(d.T, 0).In(loc).Format(time.DateTime) != "2026-12-21 00:00:00" || *d.Disk != 81 || *d.Mem != 55 || *d.CPU != 100 || d.Up != 30 || d.Down != 0 {
		t.Fatalf("first day: %+v", d)
	}
	if d := s.Days[1]; d.Disk != nil || d.Down != 30 || d.Updates != 2 {
		t.Fatalf("second day: %+v", d)
	}

	// No more is kept than needed.
	for i := range keepHours + 50 {
		h.addOnline("x", now.Add(time.Duration(i)*time.Hour), true, time.Second)
	}
	if s := h.get("x"); len(s.Hours) != keepHours || s.Hours[len(s.Hours)-1].T != now.Add(time.Duration(keepHours+49)*time.Hour).Truncate(time.Hour).Unix() {
		t.Fatalf("%d hours", len(s.Hours))
	}
	h.remove("x")
	if len(h.get("x").Hours) != 0 {
		t.Fatal("not removed")
	}
	h.load([]byte("{broken"))
	h.addOnline("x", now, true, time.Second)
}

func dayList(now time.Time, disk ...float64) []bucket {
	var out []bucket
	for i, v := range disk {
		b := bucket{T: dayStart(now).AddDate(0, 0, i-len(disk)+1).Unix()}
		if !math.IsNaN(v) {
			b.Disk = &v
		}
		out = append(out, b)
	}
	return out
}

func TestDiskForecast(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	nan := math.NaN()
	for _, c := range []struct {
		name  string
		disk  []float64
		limit int // 0: no forecast
		days  int
	}{
		{"steady", []float64{80, 81, 82, 83, 84, 85, 86, 87}, 90, 3},
		{"one clean-up", []float64{80, 81.5, 83, 84.5, 81, 82.5, 84, 85.5, 87}, 90, 4},
		{"past the warning", []float64{88, 89, 90, 91, 92}, 100, 8},
		{"with a gap", []float64{80, nan, nan, 83, 84, 85}, 90, 5},
		{"flat", []float64{80, 80.01, 80, 80.02, 80.01, 80}, 0, 0},
		{"up and down", []float64{80, 84, 79, 85, 80, 84, 79}, 0, 0},
		{"going down", []float64{90, 88, 86, 84, 82}, 0, 0},
		{"too short", []float64{80, 82, 84}, 0, 0},
		{"far away", []float64{20, 20.1, 20.2, 20.3, 20.4}, 0, 0},
	} {
		f := diskForecast(dayList(now, c.disk...), now)
		switch {
		case f == nil && c.limit != 0:
			t.Errorf("%s: no forecast", c.name)
		case f != nil && (f.Limit != c.limit || f.Days != c.days):
			t.Errorf("%s: %+v, want %d%% in %d days", c.name, *f, c.limit, c.days)
		}
	}
	if aboutDays(1) != "a day" || aboutDays(13) != "13 days" || aboutDays(14) != "2 weeks" || aboutDays(24) != "3 weeks" {
		t.Error("aboutDays")
	}
}

func TestHistoryView(t *testing.T) {
	loc := amsterdam(t)
	h := openHistory(filepath.Join(t.TempDir(), "h.json"))
	// 40 days up to now, across the end of summer time.
	now := time.Date(2026, 11, 10, 15, 30, 0, 0, loc)
	for x := now.AddDate(0, 0, -40); !x.After(now); x = x.Add(time.Hour) {
		h.addStatus("x", x, statusOf(50, 40+float64(x.Hour())))
		h.addOnline("x", x, !(x.Day() == 5 && x.Hour() < 2), time.Hour)
	}
	s := h.get("x")
	for days, want := range map[int]struct{ points, bars int }{7: {168, 7}, 30: {121, 30}, 365: {41, 52}} {
		v := s.view(now, days)
		if len(v.Points) != want.points || len(v.Online) != want.bars {
			t.Errorf("%d days: %d points, %d bars", days, len(v.Points), len(v.Online))
		}
		if last := v.Online[len(v.Online)-1]; last.To != "2026-11-10" {
			t.Errorf("%d days: ends at %s", days, last.To)
		}
		if days < 365 && (v.MemLow == nil || *v.MemLow != 42 || *v.MemHigh != 61) {
			t.Errorf("%d days: usual %v", days, v.MemLow)
		}
		for _, b := range v.Online {
			if days < 365 && (b.Down > 0) != (b.From == "2026-11-05") {
				t.Errorf("%d days: %+v", days, b)
			}
		}
		if days == 7 && v.Down != 7200 {
			t.Errorf("down %d", v.Down)
		}
	}
	if v := (series{}).view(now, 30); len(v.Points) != 0 || len(v.Online) != 30 || v.Since != 0 {
		t.Errorf("empty: %+v", v)
	}
}

func TestSampleOnline(t *testing.T) {
	m := newTestManager(t)
	fake := hatest.New(t)
	api := newAPI(t, m)
	id := addDirect(t, m, api, "Kantoor", fake.URL)
	base := time.Now().Add(-2 * time.Hour) // so that no sample is in the future
	up := func() (n int) {
		for _, d := range m.history.get(id).Days {
			n += d.Up
		}
		return n
	}
	m.sampleOnline(base)
	m.sampleOnline(base.Add(30 * time.Second))
	if up() != 0 {
		t.Fatal("counted right after the start")
	}
	m.started = base.Add(-time.Hour)
	m.sampleOnline(base.Add(60 * time.Second))
	m.sampleOnline(base.Add(time.Hour)) // the machine slept
	m.sampleOnline(base.Add(time.Hour + 30*time.Second))
	if up() != 60 {
		t.Fatalf("up %d seconds", up())
	}
	code, out := api.send("GET", "/api/instances/"+id+"/history?range=7d", "")
	if code != 200 || out["up"] != 60.0 || len(out["online"].([]any)) != 7 {
		t.Fatalf("history: %d %v", code, out)
	}
	if code, _ := api.send("GET", "/api/instances/"+id+"/history?range=2d", ""); code != 400 {
		t.Fatalf("unknown range: %d", code)
	}
	if code, _ := api.send("DELETE", "/api/instances/"+id, ""); code != 200 || len(m.history.get(id).Days) != 0 {
		t.Fatal("history of a removed instance is kept")
	}
}
