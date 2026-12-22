package manager

// Notifications: events of chosen kinds are bundled for a short moment and
// sent through Home Assistant's notify service on a chosen instance, and/or
// by e-mail.

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/BlameTheDNS/HassFleet/internal/ha"
	"github.com/BlameTheDNS/HassFleet/internal/proto"
)

// Kinds of events that can be sent as a notification.
const (
	kindOffline     = "offline"       // offline for a while, and back
	kindIntegration = "integration"   // integration failed to set up, and works again
	kindUpdates     = "updates"       // new updates available
	kindUpdateDone  = "update_result" // an update finished or did not work
	kindBackup      = "backup"        // last backup became too old
	kindSecurity    = "security"      // sign-in and account changes
	kindHealth      = "health"        // disk almost full, batteries low
)

var notifyKinds = []string{kindOffline, kindIntegration, kindUpdates, kindUpdateDone, kindBackup, kindHealth, kindSecurity}

// NotifySettings is stored in hassfleet.json.
type NotifySettings struct {
	Kinds          map[string]bool `json:"kinds"`
	OfflineMinutes int             `json:"offline_minutes"`

	HAEnabled  bool   `json:"ha_enabled"`
	HAInstance string `json:"ha_instance,omitempty"`
	HAService  string `json:"ha_service,omitempty"`

	MailEnabled  bool     `json:"mail_enabled"`
	MailHost     string   `json:"mail_host,omitempty"`
	MailPort     int      `json:"mail_port,omitempty"`
	MailSecurity string   `json:"mail_security,omitempty"` // starttls, tls, none
	MailUser     string   `json:"mail_user,omitempty"`
	MailPassword string   `json:"mail_password,omitempty"` // sealed
	MailFrom     string   `json:"mail_from,omitempty"`
	MailTo       []string `json:"mail_to,omitempty"`

	Weekly *WeeklySettings `json:"weekly,omitempty"` // see weekly.go
}

func defaultNotify() *NotifySettings {
	return &NotifySettings{
		Kinds:          map[string]bool{kindOffline: true, kindIntegration: true, kindUpdateDone: true, kindBackup: true, kindHealth: true, kindSecurity: true},
		OfflineMinutes: 5, MailPort: 587, MailSecurity: "starttls",
	}
}

func (d *Data) notify() *NotifySettings {
	if d.Notify == nil {
		d.Notify = defaultNotify()
	}
	return d.Notify
}

// notifier bundles events and sends them.
type notifier struct {
	mu       sync.Mutex
	pending  []Event
	timer    *time.Timer
	lastErr  map[string]string // channel -> last error, for the settings page
	lastSent map[string]time.Time
}

var bundleDelay = 20 * time.Second // a var so tests can shorten it

// queue is called for every event. Events without a kind, or of a kind
// that is switched off, are not sent.
func (m *Manager) queueNotify(e Event) {
	if e.Kind == "" {
		return
	}
	on := false
	m.store.View(func(d *Data) {
		n := d.Notify
		if n == nil {
			n = defaultNotify()
		}
		on = n.Kinds[e.Kind] && (n.HAEnabled || n.MailEnabled)
	})
	if !on {
		return
	}
	nt := &m.notifier
	nt.mu.Lock()
	defer nt.mu.Unlock()
	nt.pending = append(nt.pending, e)
	if nt.timer == nil {
		nt.timer = time.AfterFunc(bundleDelay, m.flushNotify)
	}
}

func (m *Manager) flushNotify() {
	nt := &m.notifier
	nt.mu.Lock()
	list := nt.pending
	nt.pending, nt.timer = nil, nil
	nt.mu.Unlock()
	if len(list) == 0 {
		return
	}
	title, body := composeNotify(list)
	m.sendNotify(title, body, "")
}

// composeNotify turns events into one title and message.
func composeNotify(list []Event) (string, string) {
	line := func(e Event) string {
		if e.Instance != "" {
			return e.Instance + ": " + e.Text
		}
		return e.Text
	}
	if len(list) == 1 {
		e := list[0]
		if e.Instance != "" {
			return "HassFleet · " + e.Instance, e.Text
		}
		return "HassFleet", e.Text
	}
	lines := make([]string, 0, len(list))
	for _, e := range list {
		lines = append(lines, "• "+line(e))
	}
	return fmt.Sprintf("HassFleet · %d alerts", len(list)), strings.Join(lines, "\n")
}

// message is what is sent. The mail gets mailText and mailHTML when set, and
// body otherwise.
type message struct{ title, body, mailText, mailHTML string }

func (m *Manager) sendNotify(title, body, only string) map[string]error {
	return m.sendMessage(message{title: title, body: body}, only)
}

// sendMessage sends to every enabled channel, or only to one ("ha", "mail").
func (m *Manager) sendMessage(msg message, only string) map[string]error {
	var n NotifySettings
	m.store.View(func(d *Data) { n = *d.notify() })
	out := map[string]error{}
	if n.HAEnabled && (only == "" || only == "ha") {
		out["ha"] = m.sendHA(n, msg.title, msg.body)
	}
	if n.MailEnabled && (only == "" || only == "mail") {
		out["mail"] = m.sendMail(n, msg)
	}
	nt := &m.notifier
	nt.mu.Lock()
	if nt.lastErr == nil {
		nt.lastErr, nt.lastSent = map[string]string{}, map[string]time.Time{}
	}
	for ch, err := range out {
		if err != nil {
			nt.lastErr[ch] = err.Error()
			log.Printf("notification via %s failed: %v", ch, err)
		} else {
			nt.lastErr[ch] = ""
			nt.lastSent[ch] = time.Now().UTC()
		}
	}
	nt.mu.Unlock()
	return out
}

func (m *Manager) sendHA(n NotifySettings, title, body string) error {
	if n.HAInstance == "" || n.HAService == "" {
		return errors.New("choose an instance and a notify service")
	}
	if len(body) > 3900 {
		body = body[:3900] + "…"
	}
	in, _, ok := m.findInstance(n.HAInstance)
	if !ok {
		return errors.New("the instance for notifications no longer exists")
	}
	if in.Mode == "direct" {
		c, err := m.directClient(in)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return c.Notify(ctx, n.HAService, title, body)
	}
	resp, err := m.call(in.ID, proto.Request{Op: proto.OpNotify, Service: n.HAService, Title: title, Message: body}, 40*time.Second)
	if resp != nil && !resp.OK {
		return connectorErr(resp.Error)
	}
	return err
}

func connectorErr(msg string) error {
	if msg == "operation not allowed" {
		return errors.New("update the HassFleet Connector on this instance to 0.5.0 or later")
	}
	return errors.New(msg)
}

// notifyServices lists notify services on an instance.
func (m *Manager) notifyServices(id string) ([]string, error) {
	in, _, ok := m.findInstance(id)
	if !ok {
		return nil, errors.New("unknown instance")
	}
	if in.Mode == "direct" {
		c, err := m.directClient(in)
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return c.NotifyServices(ctx)
	}
	resp, err := m.call(id, proto.Request{Op: proto.OpNotifyServices}, 40*time.Second)
	if resp != nil && !resp.OK {
		return nil, connectorErr(resp.Error)
	}
	if err != nil {
		return nil, err
	}
	return resp.Services, nil
}

// ---- e-mail -------------------------------------------------------------------

func (m *Manager) sendMail(n NotifySettings, msg message) error {
	if n.MailHost == "" || n.MailFrom == "" || len(n.MailTo) == 0 {
		return errors.New("fill in the mail server, sender and at least one recipient")
	}
	pass := ""
	if n.MailPassword != "" {
		var err error
		if pass, err = m.store.open(n.MailPassword); err != nil {
			return err
		}
	}
	text := msg.body
	if msg.mailText != "" {
		text = msg.mailText
	}
	return sendMail(n, pass, msg.title, text+"\n\n--\nSent by HassFleet. Choose what is sent under Settings › Notifications.\n", msg.mailHTML)
}

func sendMail(n NotifySettings, pass, subject, body, html string) error {
	from, err := mail.ParseAddress(n.MailFrom)
	if err != nil {
		return fmt.Errorf("sender address: %v", err)
	}
	var to []*mail.Address
	for _, t := range n.MailTo {
		a, err := mail.ParseAddress(t)
		if err != nil {
			return fmt.Errorf("recipient %q: %v", t, err)
		}
		to = append(to, a)
	}
	addr := net.JoinHostPort(n.MailHost, strconv.Itoa(n.MailPort))
	tcfg := &tls.Config{ServerName: n.MailHost, MinVersion: tls.VersionTLS12}
	var conn net.Conn
	d := &net.Dialer{Timeout: 20 * time.Second}
	if n.MailSecurity == "tls" {
		conn, err = tls.DialWithDialer(d, "tcp", addr, tcfg)
	} else {
		conn, err = d.Dial("tcp", addr)
	}
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Now().Add(60 * time.Second))
	c, err := smtp.NewClient(conn, n.MailHost)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if n.MailSecurity == "starttls" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("the mail server does not offer STARTTLS")
		}
		if err := c.StartTLS(tcfg); err != nil {
			return err
		}
	}
	if n.MailUser != "" {
		// net/smtp only sends the password over TLS or to localhost.
		if err := c.Auth(smtp.PlainAuth("", n.MailUser, pass, n.MailHost)); err != nil {
			return fmt.Errorf("sign-in at the mail server: %v", err)
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return err
	}
	var toHdr []string
	for _, a := range to {
		if err := c.Rcpt(a.Address); err != nil {
			return fmt.Errorf("recipient %s: %v", a.Address, err)
		}
		toHdr = append(toHdr, a.String())
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	subject = strings.NewReplacer("\r", " ", "\n", " ").Replace(subject)
	msg := "From: " + from.String() + "\r\n" +
		"To: " + strings.Join(toHdr, ", ") + "\r\n" +
		"Subject: " + mime.QEncoding.Encode("utf-8", subject) + "\r\n" +
		"Date: " + time.Now().Format(time.RFC1123Z) + "\r\n" +
		"Message-ID: <" + randomToken(16) + "@hassfleet>\r\n" +
		"MIME-Version: 1.0\r\n" + mailBody(body, html)
	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// mailBody returns the content headers and the content: plain text, or both
// plain text and HTML.
func mailBody(text, html string) string {
	part := func(kind, s string) string {
		var b strings.Builder
		b.WriteString("Content-Type: " + kind + "; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
		w := quotedprintable.NewWriter(&b)
		_, _ = w.Write([]byte(strings.ReplaceAll(s, "\r\n", "\n")))
		_ = w.Close()
		return b.String()
	}
	if html == "" {
		return part("text/plain", text)
	}
	sep := "hassfleet-" + randomToken(18)
	return "Content-Type: multipart/alternative; boundary=\"" + sep + "\"\r\n\r\n" +
		"--" + sep + "\r\n" + part("text/plain", text) +
		"\r\n--" + sep + "\r\n" + part("text/html", html) +
		"\r\n--" + sep + "--\r\n"
}

// ---- offline watch --------------------------------------------------------------

// watchOffline notices instances that stay offline for the configured
// minutes, and tells when they are back.
func (m *Manager) watchOffline() {
	for {
		time.Sleep(30 * time.Second)
		now := time.Now()
		m.checkOffline(now)
		m.sampleOnline(now)
		m.checkWeekly(now)
		m.sweepOpen(now)
	}
}

func (m *Manager) checkOffline(now time.Time) {
	type inst struct{ id, name, mode string }
	var list []inst
	minutes := 5
	m.store.View(func(d *Data) {
		minutes = d.notify().OfflineMinutes
		for _, in := range d.Instances {
			if in.Enrolled || in.Mode == "direct" {
				list = append(list, inst{in.ID, in.Name, in.Mode})
			}
		}
	})
	var events []Event
	m.mu.Lock()
	for _, in := range list {
		l := m.getLive(in.id)
		online := l.isOnline(in.mode)
		switch {
		case !l.restartAt.IsZero():
			// Restarting: being away for a while is expected, and
			// waitRestart reports when it does not come back.
			l.offlineSince = time.Time{}
		case online:
			if l.offlineNotified {
				events = append(events, Event{Level: "info", Kind: kindOffline, Instance: in.name, InstID: in.id,
					Text: "Online again after " + roughDuration(now.Sub(l.offlineSince))})
			}
			l.offlineSince, l.offlineNotified = time.Time{}, false
		case l.offlineSince.IsZero():
			l.offlineSince = now
		case !l.offlineNotified && now.Sub(l.offlineSince) >= time.Duration(minutes)*time.Minute:
			l.offlineNotified = true
			events = append(events, Event{Level: "warning", Kind: kindOffline, Instance: in.name, InstID: in.id,
				Text: "Offline for " + roughDuration(now.Sub(l.offlineSince))})
		}
	}
	m.mu.Unlock()
	for _, e := range events {
		m.addEvent(e)
	}
}

func roughDuration(d time.Duration) string {
	switch {
	case d < 2*time.Minute:
		return "a minute"
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + " minutes"
	case d < 2*time.Hour:
		return "an hour"
	case d < 48*time.Hour:
		return strconv.Itoa(int(d.Hours())) + " hours"
	}
	return strconv.Itoa(int(d.Hours()/24)) + " days"
}

// ---- API (admin) ----------------------------------------------------------------

type notifyView struct {
	Kinds          map[string]bool      `json:"kinds"`
	OfflineMinutes int                  `json:"offline_minutes"`
	HAEnabled      bool                 `json:"ha_enabled"`
	HAInstance     string               `json:"ha_instance"`
	HAService      string               `json:"ha_service"`
	MailEnabled    bool                 `json:"mail_enabled"`
	MailHost       string               `json:"mail_host"`
	MailPort       int                  `json:"mail_port"`
	MailSecurity   string               `json:"mail_security"`
	MailUser       string               `json:"mail_user"`
	MailPassword   string               `json:"mail_password,omitempty"` // only in requests
	HasPassword    bool                 `json:"has_password"`
	MailFrom       string               `json:"mail_from"`
	MailTo         []string             `json:"mail_to"`
	LastError      map[string]string    `json:"last_error,omitempty"`
	LastSent       map[string]time.Time `json:"last_sent,omitempty"`
	Weekly         *weeklyView          `json:"weekly,omitempty"` // changed with PUT /api/notify/weekly
}

type weeklyView struct {
	WeeklySettings
	Next *time.Time `json:"next,omitempty"`
	Zone string     `json:"zone"`
}

func (m *Manager) apiGetNotify(w http.ResponseWriter, r *http.Request) {
	var v notifyView
	m.store.View(func(d *Data) {
		n := d.notify()
		v = notifyView{Kinds: map[string]bool{}, OfflineMinutes: n.OfflineMinutes, HAEnabled: n.HAEnabled, HAInstance: n.HAInstance, HAService: n.HAService,
			MailEnabled: n.MailEnabled, MailHost: n.MailHost, MailPort: n.MailPort, MailSecurity: n.MailSecurity, MailUser: n.MailUser,
			HasPassword: n.MailPassword != "", MailFrom: n.MailFrom, MailTo: append([]string{}, n.MailTo...)}
		for _, k := range notifyKinds {
			v.Kinds[k] = n.Kinds[k]
		}
		wk := n.Weekly
		if wk == nil {
			wk = defaultWeekly()
		}
		v.Weekly = &weeklyView{WeeklySettings: *wk, Zone: d.TimeZone}
	})
	if wk := v.Weekly; wk.On {
		slot := lastSlot(time.Now().In(m.zone()), wk.Day, wk.Hour).AddDate(0, 0, 7)
		wk.Next = &slot
	}
	nt := &m.notifier
	nt.mu.Lock()
	v.LastError, v.LastSent = map[string]string{}, map[string]time.Time{}
	for k, e := range nt.lastErr {
		v.LastError[k] = e
	}
	for k, t := range nt.lastSent {
		v.LastSent[k] = t
	}
	nt.mu.Unlock()
	writeJSON(w, http.StatusOK, v)
}

func (m *Manager) apiPutNotify(w http.ResponseWriter, r *http.Request) {
	var v notifyView
	if err := readJSON(r, &v); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if v.OfflineMinutes < 1 || v.OfflineMinutes > 1440 {
		writeErr(w, http.StatusBadRequest, "offline time must be between 1 and 1440 minutes")
		return
	}
	if v.HAService != "" && !ha.NotifyServicePattern.MatchString(v.HAService) {
		writeErr(w, http.StatusBadRequest, "choose a notify service from the list")
		return
	}
	if v.HAEnabled && (v.HAInstance == "" || v.HAService == "") {
		writeErr(w, http.StatusBadRequest, "choose an instance and a notify service")
		return
	}
	switch v.MailSecurity {
	case "starttls", "tls", "none":
	default:
		writeErr(w, http.StatusBadRequest, "choose STARTTLS, TLS or none")
		return
	}
	v.MailHost = strings.TrimSpace(v.MailHost)
	var to []string
	for _, t := range v.MailTo {
		if t = strings.TrimSpace(t); t == "" {
			continue
		}
		if _, err := mail.ParseAddress(t); err != nil {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("recipient %q is not an e-mail address", t))
			return
		}
		to = append(to, t)
	}
	if v.MailFrom = strings.TrimSpace(v.MailFrom); v.MailFrom != "" {
		if _, err := mail.ParseAddress(v.MailFrom); err != nil {
			writeErr(w, http.StatusBadRequest, "the sender is not an e-mail address")
			return
		}
	}
	if v.MailEnabled && (v.MailHost == "" || v.MailFrom == "" || len(to) == 0) {
		writeErr(w, http.StatusBadRequest, "fill in the mail server, sender and at least one recipient")
		return
	}
	if v.MailPort < 1 || v.MailPort > 65535 {
		writeErr(w, http.StatusBadRequest, "the mail port must be between 1 and 65535")
		return
	}
	if v.MailSecurity == "none" && v.MailUser != "" && !isLoopbackHost(v.MailHost) {
		writeErr(w, http.StatusBadRequest, "a password is only sent over an encrypted connection; choose STARTTLS or TLS")
		return
	}
	err := m.store.Update(func(d *Data) error {
		if v.HAInstance != "" && d.instance(v.HAInstance) == nil {
			return errors.New("unknown instance")
		}
		n := d.notify()
		n.Kinds = map[string]bool{}
		for _, k := range notifyKinds {
			n.Kinds[k] = v.Kinds[k]
		}
		n.OfflineMinutes = v.OfflineMinutes
		n.HAEnabled, n.HAInstance, n.HAService = v.HAEnabled, v.HAInstance, v.HAService
		n.MailEnabled, n.MailHost, n.MailPort, n.MailSecurity, n.MailUser = v.MailEnabled, v.MailHost, v.MailPort, v.MailSecurity, strings.TrimSpace(v.MailUser)
		n.MailFrom, n.MailTo = v.MailFrom, to
		// An empty password keeps the stored one; "-" removes it.
		switch v.MailPassword {
		case "":
		case "-":
			n.MailPassword = ""
		default:
			n.MailPassword = m.store.seal(v.MailPassword)
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	m.audit(r, "info", "", "Notification settings changed")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func isLoopbackHost(h string) bool {
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func (m *Manager) apiTestNotify(w http.ResponseWriter, r *http.Request) {
	var req struct{ Channel string }
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Channel != "ha" && req.Channel != "mail" {
		writeErr(w, http.StatusBadRequest, "unknown channel")
		return
	}
	res := m.sendNotify("HassFleet · Test", "This is a test from HassFleet, sent by "+currentUser(r).Name+". Notifications work.", req.Channel)
	err, tried := res[req.Channel]
	if !tried {
		writeErr(w, http.StatusBadRequest, "switch this channel on and save first")
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) apiNotifyServices(w http.ResponseWriter, r *http.Request) {
	list, err := m.notifyServices(r.URL.Query().Get("instance"))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// ---- status changes ---------------------------------------------------------------

// newUpdates names updates in cur that were not offered in old. The first
// status of an instance only sets the baseline.
func newUpdates(old, cur *ha.Status) []string {
	if old == nil || cur == nil {
		return nil
	}
	seen := map[string]bool{}
	for _, u := range old.Updates {
		seen[u.EntityID+"@"+u.Latest] = true
	}
	var out []string
	for _, u := range cur.Updates {
		if u.Latest != "" && u.Latest != u.Installed && !seen[u.EntityID+"@"+u.Latest] {
			out = append(out, u.Title+" "+u.Latest)
		}
	}
	return out
}

// backupChange tells whether the last backup was too old before and now.
func backupChange(old, cur *ha.Status, days int, now time.Time) (was, is, known bool) {
	overdue := func(s *ha.Status) (bool, bool) {
		if s == nil || !s.Backup.Available {
			return false, false
		}
		return s.Backup.LastBackup == nil || now.Sub(*s.Backup.LastBackup) > time.Duration(days)*24*time.Hour, true
	}
	was, k1 := overdue(old)
	is, k2 := overdue(cur)
	return was, is, k1 && k2
}

// diskFull is the share of the disk in use, in percent, from which
// HassFleet warns.
const diskFull = 90

func diskPercent(s *ha.Status) (int, bool) {
	if s == nil || s.Host == nil || s.Host.DiskTotal <= 0 {
		return 0, false
	}
	return int(s.Host.DiskUsed / s.Host.DiskTotal * 100), true
}

// healthChanges reports a disk that fills up or has room again, and
// batteries that ran low since the last status.
func healthChanges(old, cur *ha.Status, name, id string) []Event {
	var out []Event
	if was, ok1 := diskPercent(old); ok1 {
		if now, ok2 := diskPercent(cur); ok2 {
			switch {
			case was < diskFull && now >= diskFull:
				out = append(out, Event{Level: "warning", Instance: name, InstID: id, Kind: kindHealth,
					Text: fmt.Sprintf("Disk almost full: %d%% used, %.1f GB free", now, cur.Host.DiskTotal-cur.Host.DiskUsed)})
			case was >= diskFull && now < diskFull:
				out = append(out, Event{Level: "info", Instance: name, InstID: id, Kind: kindHealth,
					Text: fmt.Sprintf("Disk has room again: %d%% used", now)})
			}
		}
	}
	if old != nil && old.Health != nil && cur != nil && cur.Health != nil && old.Health.LowBattery != nil {
		was := map[string]bool{}
		for _, b := range old.Health.LowBattery {
			was[b.Name] = true
		}
		var low []string
		for _, b := range cur.Health.LowBattery {
			if !was[b.Name] {
				if b.Level >= 0 {
					low = append(low, fmt.Sprintf("%s (%d%%)", b.Name, b.Level))
				} else {
					low = append(low, b.Name)
				}
			}
		}
		if len(low) > 0 {
			out = append(out, Event{Level: "warning", Instance: name, InstID: id, Kind: kindHealth, Text: "Battery low: " + joinNames(low)})
		}
	}
	return out
}
