package manager

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/BlameTheDNS/HassFleet/internal/connector"
	"github.com/BlameTheDNS/HassFleet/internal/enroll"
	"github.com/BlameTheDNS/HassFleet/internal/ha"
	"github.com/BlameTheDNS/HassFleet/internal/hatest"
)

func TestNotifyThroughConnector(t *testing.T) {
	bundleDelay = 50 * time.Millisecond
	m := newTestManager(t)
	fake := hatest.New(t)
	id, keyText := addInstance(t, m, "Thuis")
	key, _ := enroll.Decode(keyText)
	c := &connector.Connector{Key: key, Client: ha.New(fake.URL, hatest.Token), Mode: "app", StatePath: filepath.Join(t.TempDir(), "s.json"), Version: "test"}
	runConnector(t, c)
	waitFor(t, "online", func() bool { return m.testView(id).Online })

	list, err := m.notifyServices(id)
	if err != nil || strings.Join(list, ",") != "mobile_app_pixel,persistent_notification,send_message" {
		t.Fatalf("services = %v, %v", list, err)
	}

	srv := httptest.NewServer(m.Handler())
	defer srv.Close()
	cookie := signedIn(t, m)
	put := func(body string) int {
		req, _ := http.NewRequest("PUT", srv.URL+"/api/notify", strings.NewReader(body))
		req.Header.Set("X-HassFleet", "1")
		req.Header.Set("Cookie", cookie)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	base := `"offline_minutes":5,"mail_port":587,"mail_security":"starttls","kinds":{"integration":true}`
	if code := put(`{` + base + `,"ha_enabled":true,"ha_instance":"` + id + `","ha_service":"../update/install"}`); code != 400 {
		t.Fatalf("bad service accepted: %d", code)
	}
	if code := put(`{` + base + `,"ha_enabled":true,"ha_instance":"` + id + `","ha_service":"mobile_app_pixel"}`); code != 200 {
		t.Fatalf("save: %d", code)
	}

	// Only kinds that are switched on are sent; close events are bundled.
	m.addEvent(Event{Level: "error", Instance: "Thuis", Text: "Integration SolarEdge failed to set up", Kind: kindIntegration})
	m.addEvent(Event{Level: "info", Instance: "Thuis", Text: "New updates: Core 2026.12.1", Kind: kindUpdates})
	m.addEvent(Event{Level: "info", Text: "Logged out"})
	m.addEvent(Event{Level: "info", Instance: "Thuis", Text: "Integration Hue works again", Kind: kindIntegration})
	waitFor(t, "notification", func() bool { return len(fake.Notified()) == 1 })
	got := fake.Notified()[0]
	msg, _ := got["message"].(string)
	if got["service"] != "mobile_app_pixel" || got["title"] != "HassFleet · 2 alerts" ||
		!strings.Contains(msg, "Thuis: Integration SolarEdge failed") || !strings.Contains(msg, "Hue works again") || strings.Contains(msg, "Core") {
		t.Fatalf("notification = %v", got)
	}

	// The test button sends right away.
	req, _ := http.NewRequest("POST", srv.URL+"/api/notify/test", strings.NewReader(`{"channel":"ha"}`))
	req.Header.Set("X-HassFleet", "1")
	req.Header.Set("Cookie", cookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("test: %v %v", resp, err)
	}
	if n := fake.Notified(); len(n) != 2 || n[1]["title"] != "HassFleet · Test" {
		t.Fatalf("test notification = %v", n)
	}
}

// fakeSMTP accepts one plain SMTP conversation and returns what it got.
func fakeSMTP(t *testing.T) (int, func() string) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	var mu sync.Mutex
	var got strings.Builder
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		rd := bufio.NewReader(conn)
		say := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
		say("220 fake")
		inData := false
		for {
			line, err := rd.ReadString('\n')
			if err != nil {
				return
			}
			mu.Lock()
			got.WriteString(line)
			mu.Unlock()
			switch {
			case inData:
				if line == ".\r\n" {
					inData = false
					say("250 queued")
				}
			case strings.HasPrefix(line, "EHLO"):
				say("250-fake")
				say("250 8BITMIME")
			case strings.HasPrefix(line, "DATA"):
				inData = true
				say("354 go")
			case strings.HasPrefix(line, "QUIT"):
				say("221 bye")
				return
			default:
				say("250 ok")
			}
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, func() string {
		<-done
		mu.Lock()
		defer mu.Unlock()
		return got.String()
	}
}

func TestNotifyMail(t *testing.T) {
	port, got := fakeSMTP(t)
	n := NotifySettings{MailHost: "127.0.0.1", MailPort: port, MailSecurity: "none", MailFrom: "HassFleet <fleet@example.com>", MailTo: []string{"me@example.com"}}
	if err := sendMail(n, "", "HassFleet · Thuis", "Offline for 5 minutes", ""); err != nil {
		t.Fatal(err)
	}
	s := got()
	for _, want := range []string{"MAIL FROM:<fleet@example.com>", "RCPT TO:<me@example.com>", "Subject: =?utf-8?q?HassFleet_=C2=B7_Thuis?=", "Offline for 5 minutes"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in:\n%s", want, s)
		}
	}
}

func TestStatusChanges(t *testing.T) {
	old := &ha.Status{Updates: []ha.Update{{EntityID: "update.core", Title: "Core", Installed: "1", Latest: "2"}}}
	cur := &ha.Status{Updates: []ha.Update{{EntityID: "update.core", Title: "Core", Installed: "1", Latest: "2"}, {EntityID: "update.z2m", Title: "Zigbee2MQTT", Installed: "1", Latest: "1.1"}}}
	if got := newUpdates(nil, cur); got != nil {
		t.Fatalf("first status must only set the baseline: %v", got)
	}
	if got := newUpdates(old, cur); strings.Join(got, ",") != "Zigbee2MQTT 1.1" {
		t.Fatalf("new updates = %v", got)
	}

	now := time.Now()
	recent, stale := now.Add(-time.Hour), now.Add(-10*24*time.Hour)
	b := func(t *time.Time) *ha.Status {
		return &ha.Status{Backup: ha.BackupInfo{Available: true, LastBackup: t}}
	}
	if was, is, known := backupChange(b(&recent), b(&stale), 7, now); !known || was || !is {
		t.Fatalf("backup going stale: %v %v %v", was, is, known)
	}
	if _, _, known := backupChange(nil, b(&stale), 7, now); known {
		t.Fatal("first status must only set the baseline")
	}

	// Offline: told once after the set minutes, and again when back.
	m := newTestManager(t)
	in := &Instance{ID: "x", Name: "Thuis", Mode: "direct", Created: now}
	_ = m.store.Update(func(d *Data) error { d.Instances = append(d.Instances, in); return nil })
	m.mu.Lock()
	m.getLive("x").lastError = "connection refused"
	m.mu.Unlock()
	count := func() (n int, last string) {
		m.mu.Lock()
		defer m.mu.Unlock()
		for _, e := range m.events {
			if e.Kind == kindOffline {
				n, last = n+1, e.Text
			}
		}
		return
	}
	m.checkOffline(now)
	m.checkOffline(now.Add(4 * time.Minute))
	if n, _ := count(); n != 0 {
		t.Fatal("told too early")
	}
	m.checkOffline(now.Add(6 * time.Minute))
	m.checkOffline(now.Add(7 * time.Minute))
	if n, last := count(); n != 1 || last != "Offline for 6 minutes" {
		t.Fatalf("offline events: %d %q", n, last)
	}
	m.mu.Lock()
	l := m.getLive("x")
	l.lastError, l.lastOK = "", now
	m.mu.Unlock()
	m.checkOffline(now.Add(30 * time.Minute))
	if n, last := count(); n != 2 || last != "Online again after 30 minutes" {
		t.Fatalf("back online: %d %q", n, last)
	}
}

// runConnector runs c until the test ends, and waits for it to stop before
// the test's temporary directories are removed.
func runConnector(t *testing.T, c *connector.Connector) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = c.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
}
