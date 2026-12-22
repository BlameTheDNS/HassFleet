package manager

import (
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/BlameTheDNS/HassFleet/internal/ha"
	"github.com/BlameTheDNS/HassFleet/internal/hatest"
)

func TestLastSlot(t *testing.T) {
	loc := amsterdam(t)
	at := func(s string) time.Time {
		x, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	for _, c := range []struct {
		now       string
		day, hour int
		want      string
	}{
		{"2026-12-20 18:00", 0, 18, "2026-12-20 18:00"}, // Sunday
		{"2026-12-20 17:59", 0, 18, "2026-12-13 18:00"},
		{"2026-12-22 09:00", 0, 18, "2026-12-20 18:00"},
		{"2026-12-22 09:00", 2, 8, "2026-12-22 08:00"},
		{"2026-12-22 09:00", 3, 8, "2026-12-16 08:00"},
		{"2026-10-27 09:00", 6, 12, "2026-10-24 12:00"}, // across the change of the clock
		{"2027-01-02 09:00", 5, 0, "2027-01-01 00:00"},
	} {
		if got := lastSlot(at(c.now), c.day, c.hour); !got.Equal(at(c.want)) {
			t.Errorf("%s, day %d %d:00: %s, want %s", c.now, c.day, c.hour, got.Format(time.DateTime), c.want)
		}
	}
}

func TestWeeklyWords(t *testing.T) {
	if s := onlineText(9999, 1); s != "99.9%" {
		t.Error(s)
	}
	if onlineText(0, 0) != "–" || onlineText(5, 0) != "100%" {
		t.Error("onlineText")
	}
	for sec, want := range map[int]string{20: "1 min", 720: "12 min", 17520: "4 h 52 min", 7200: "2 h", 3 * 86400: "3 days"} {
		if got := hoursText(sec); got != want {
			t.Errorf("%d: %s, want %s", sec, got, want)
		}
	}
}

// weeklyManager has two instances in the state of the design: one with a disk
// that fills up and one without recent backups that is offline.
func weeklyManager(t *testing.T, now time.Time) *Manager {
	m := newTestManager(t)
	_ = m.store.Update(func(d *Data) error {
		d.Instances = []*Instance{{ID: "a", Name: "Julian <b>", Mode: "direct"}, {ID: "b", Name: "Oma", Mode: "app", Enrolled: true}, {ID: "c", Name: "New", Mode: "app"}}
		d.notify().Weekly = &WeeklySettings{URL: "https://fleet.example.com"}
		return nil
	})
	yesterday, old := now.AddDate(0, 0, -1), now.AddDate(0, 0, -9)
	a := m.getLive("a")
	a.lastOK, a.status = now, &ha.Status{
		Host: &ha.HostInfo{DiskTotal: 100, DiskUsed: 87}, Updates: []ha.Update{{}, {}},
		Backup: ha.BackupInfo{Available: true, LastBackup: &yesterday},
		Health: &ha.Health{LowBattery: []ha.Battery{{Name: "Voordeur sensor", Level: 8}}}}
	b := m.getLive("b")
	b.offlineSince, b.status = now.Add(-5*time.Hour), &ha.Status{Backup: ha.BackupInfo{Available: true, LastBackup: &old, LastFailed: "no space"}}
	m.history.inst["a"] = &series{Days: dayList(now, 81, 82, 83, 84, 85, 86, 87)}
	for i := range m.history.inst["a"].Days {
		m.history.inst["a"].Days[i].Up = 86400
	}
	m.history.inst["a"].Days[2].Updates = 3
	m.history.inst["b"] = &series{Days: []bucket{{T: dayStart(now).AddDate(0, 0, -20).Unix(), Down: 9999}, {T: dayStart(now).AddDate(0, 0, -4).Unix(), Up: 86400 - 17520, Down: 17520}}}
	return m
}

func TestWeeklySummary(t *testing.T) {
	now := time.Date(2026, 12, 20, 18, 0, 0, 0, time.Local) // a Sunday
	s := weeklyManager(t, now).weekly(now)
	if s.Title != "Your week: 3 things need you" || s.Period != "14 to 20 December · 2 instances" {
		t.Fatalf("%s / %s", s.Title, s.Period)
	}
	want := []weekItem{
		{"Julian <b>", "disk almost full", "87% used, reaches 90% in about 3 days"},
		{"Oma", "offline", "HassFleet cannot reach it, for 5 hours now"},
		{"Oma", "no backup for 9 days", "The last attempt failed: no space"},
	}
	for i, w := range want {
		if s.Items[i] != w {
			t.Errorf("item %d: %+v", i, s.Items[i])
		}
	}
	if r := s.Rows[0]; r.Online != "100%" || r.Updates != "3 done, 2 waiting" || r.Backup != "Yesterday" || strings.Join(r.Notes, "|") != "Voordeur sensor battery 8%" {
		t.Errorf("%+v", r)
	}
	if r := s.Rows[1]; r.Online != "79.7%" || !r.OnlineBad || r.Updates != "Up to date" || !r.BackupBad || strings.Join(r.Notes, "|") != "Offline Wednesday, 4 h 52 min" {
		t.Errorf("%+v", r)
	}
	html := s.html()
	for _, w := range []string{"Julian &lt;b&gt;: disk almost full", `href="https://fleet.example.com"`, "Offline Wednesday, 4 h 52 min", "</html>"} {
		if !strings.Contains(html, w) {
			t.Errorf("not in the mail: %s", w)
		}
	}
	if !strings.Contains(s.short(), "• Oma: offline. HassFleet cannot reach it") || !strings.Contains(s.text(), "Open HassFleet: https://fleet.example.com") {
		t.Error(s.short(), s.text())
	}
	good := weekSummary{Period: "14 to 20 December · 1 instance", Up: 10, Done: 2}
	if good.short() != "14 to 20 December · 1 instance, 100% online, 2 updates done" {
		t.Error(good.short())
	}
}

// The mail holds the same summary as text and as HTML, whole after decoding.
func TestWeeklyMail(t *testing.T) {
	now := time.Now()
	s := weeklyManager(t, now).weekly(now)
	port, got := fakeSMTP(t)
	n := NotifySettings{MailHost: "127.0.0.1", MailPort: port, MailSecurity: "none", MailFrom: "fleet@example.com", MailTo: []string{"me@example.com"}}
	if err := sendMail(n, "", s.Title, s.text(), s.html()); err != nil {
		t.Fatal(err)
	}
	_, raw, _ := strings.Cut(got(), "DATA\r\n")
	msg, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	kind, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil || kind != "multipart/alternative" {
		t.Fatalf("%s %v", kind, err)
	}
	r := multipart.NewReader(msg.Body, params["boundary"])
	for _, want := range []struct{ kind, text string }{{"text/plain; charset=utf-8", s.text()}, {"text/html; charset=utf-8", s.html()}} {
		p, err := r.NextRawPart()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(quotedprintable.NewReader(p))
		if err != nil || p.Header.Get("Content-Type") != want.kind || strings.ReplaceAll(string(body), "\r\n", "\n") != want.text {
			t.Fatalf("%s: %v\n%s", p.Header.Get("Content-Type"), err, body)
		}
	}
	for _, l := range strings.Split(raw, "\r\n") {
		if len(l) > 998 {
			t.Fatalf("line of %d characters", len(l))
		}
	}
}

func TestWeeklySchedule(t *testing.T) {
	m := newTestManager(t)
	fake := hatest.New(t)
	api := newAPI(t, m)
	id := addDirect(t, m, api, "Kantoor", fake.URL)
	body := `{"on":true,"day":0,"hour":18,"zone":"Europe/Amsterdam","url":"https://fleet.example.com/#/settings"}`
	if code, _ := api.send("POST", "/api/notify/weekly", ""); code != 400 {
		t.Fatalf("sent without a channel: %d", code)
	}
	_ = m.store.Update(func(d *Data) error {
		n := d.notify()
		n.HAEnabled, n.HAInstance, n.HAService = true, id, "mobile_app_phone"
		return nil
	})
	for _, bad := range []string{`{"on":true,"day":7,"hour":1}`, `{"on":true,"day":1,"hour":24}`, `{"on":true,"zone":"Mars/Base"}`, `{"on":true,"url":"javascript:alert(1)"}`} {
		if code, _ := api.send("PUT", "/api/notify/weekly", bad); code != 400 {
			t.Fatalf("%s accepted", bad)
		}
	}
	if code, out := api.send("PUT", "/api/notify/weekly", body); code != 200 {
		t.Fatalf("on: %d %v", code, out)
	}
	_, out := api.send("GET", "/api/notify", "")
	wk := out["weekly"].(map[string]any)
	if wk["url"] != "https://fleet.example.com" || wk["zone"] != "Europe/Amsterdam" || wk["next"] == nil {
		t.Fatalf("settings: %v", wk)
	}
	// Saving the other settings keeps the summary.
	if code, out := api.send("PUT", "/api/notify", `{"kinds":{},"offline_minutes":5,"ha_enabled":true,"ha_instance":"`+id+`","ha_service":"mobile_app_phone","mail_security":"starttls","mail_port":587}`); code != 200 {
		t.Fatalf("other settings: %d %v", code, out)
	}
	if _, out := api.send("GET", "/api/notify", ""); out["weekly"].(map[string]any)["on"] != true {
		t.Fatal("saving the other settings switched the summary off")
	}
	if m.zone().String() != "Europe/Amsterdam" {
		t.Fatal(m.zone())
	}

	last := time.Date(2026, 12, 13, 18, 0, 30, 0, m.zone())
	_ = m.store.Update(func(d *Data) error { d.Notify.Weekly.LastSent = last; return nil })
	m.started = last
	sent := func() int { return len(fake.Notified()) }
	due := last.AddDate(0, 0, 7)
	m.checkWeekly(due.Add(-2 * time.Minute))
	if sent() != 0 {
		t.Fatal("sent too early")
	}
	m.checkWeekly(due.Add(13 * time.Hour))
	if sent() != 0 {
		t.Fatal("sent half a day late")
	}
	m.checkWeekly(due)
	m.checkWeekly(due.Add(time.Minute))
	if sent() != 1 || !m.hasEvent("", "Weekly summary sent") {
		t.Fatalf("sent %d times", sent())
	}
	if n := fake.Notified()[0]; !strings.HasPrefix(n["title"].(string), "Your week: ") {
		t.Fatalf("%v", n)
	}
	if code, _ := api.send("POST", "/api/notify/weekly", ""); code != 200 || sent() != 2 {
		t.Fatalf("send now: %d", code)
	}
}
