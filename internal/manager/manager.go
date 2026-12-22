// Package manager is the HassFleet manager: the control port connectors dial
// into, the status poller, and the web dashboard with its JSON API.
package manager

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/hashicorp/yamux"

	"github.com/BlameTheDNS/HassFleet/internal/ha"
	"github.com/BlameTheDNS/HassFleet/internal/proto"
)

// Config is set from flags or environment.
type Config struct {
	DataDir     string
	HTTPAddr    string // dashboard, e.g. :8080
	ControlAddr string // connectors, e.g. :7443
	Version     string
}

// live is what the manager knows right now about one instance.
type live struct {
	sess             *yamux.Session
	since            time.Time
	remote           string
	connectorVersion string
	hostname         string

	status    *ha.Status
	lastOK    time.Time
	lastError string

	// A running update: when it started, and per update entity the version
	// installed at that moment, to tell when it is done.
	updating  time.Time
	updFrom   map[string]ha.Update
	updChecks int

	// For notifications: since when it is offline, and whether that was told.
	offlineSince    time.Time
	offlineNotified bool

	// When HassFleet last asked it to reload the app store by itself.
	autoChecked time.Time

	// A restart: which kind, when it was asked (zero when none runs), whether
	// the instance was seen down since, and whether it waits for its turn.
	restartKind    string
	restartAt      time.Time
	restartSawDown bool
	restartQueued  bool

	// A backup: which kind, when it started (zero when none runs), whether
	// it waits for its turn, and whether it is copied after. backupCopies
	// tells whether the connector's owner allows copies.
	backupKind   string
	backupAt     time.Time
	backupQueued bool
	backupCopy   bool
	backupCopies bool
	// Whether the connector's owner allows opening through HassFleet.
	opening bool
	// The backup being copied into HassFleet, and when copies failed.
	copying    string
	copyFailed map[string]time.Time
}

const updateGrace = 15 * time.Second

// updateProgress looks at a fresh status while an update runs. It reports
// done once nothing is in progress any more, with what was and was not
// updated. Updates that have not started yet get two more checks.
func (l *live) updateProgress(st *ha.Status, now time.Time) (done bool, updated, notUpdated []string) {
	if l.updating.IsZero() || now.Sub(l.updating) < updateGrace {
		return false, nil, nil
	}
	cur := map[string]ha.Update{}
	for _, u := range st.Updates {
		cur[u.EntityID] = u
	}
	busy := false
	for id, from := range l.updFrom {
		u, listed := cur[id]
		switch {
		case !listed || u.Installed != from.Installed:
			updated = append(updated, strings.TrimSpace(from.Title+" "+from.Latest))
		case u.InProgress:
			busy = true
		default:
			notUpdated = append(notUpdated, strings.TrimSpace(from.Title+" (still "+from.Installed+")"))
		}
	}
	if busy {
		l.updChecks = 0
		return false, nil, nil
	}
	if len(notUpdated) > 0 && l.updChecks < 2 {
		l.updChecks++
		return false, nil, nil
	}
	sort.Strings(updated)
	sort.Strings(notUpdated)
	return true, updated, notUpdated
}

// failedChanges compares failed integrations between two statuses.
// The first status after a start only sets the baseline, so a restart does
// not log every failure again; the instance page shows them anyway.
func failedChanges(old, cur *ha.Status) (broke, fixed []ha.FailedEntry) {
	if old == nil || cur == nil || cur.FailedEntries == nil {
		return nil, nil
	}
	was := map[string]bool{}
	for _, e := range old.FailedEntries {
		was[e.EntryID] = true
	}
	now := map[string]bool{}
	for _, e := range cur.FailedEntries {
		now[e.EntryID] = true
		if !was[e.EntryID] {
			broke = append(broke, e)
		}
	}
	if old.FailedEntries != nil {
		for _, e := range old.FailedEntries {
			if !now[e.EntryID] {
				fixed = append(fixed, e)
			}
		}
	}
	return broke, fixed
}

// Event is one line in the activity log.
type Event struct {
	At       time.Time `json:"at"`
	Level    string    `json:"level"` // info, warning, error
	Instance string    `json:"instance,omitempty"`
	InstID   string    `json:"instance_id,omitempty"`
	Text     string    `json:"text"`
	User     string    `json:"user,omitempty"` // who did it, for actions people take
	IP       string    `json:"ip,omitempty"`
	// Kind marks events that can be sent as a notification (see notify.go).
	Kind string `json:"kind,omitempty"`
}

// identity is the certificate of the control port, which connectors pin by
// its fingerprint. Restoring a backup replaces it.
type identity struct {
	cert        tls.Certificate
	fingerprint string
}

// Manager ties everything together.
type Manager struct {
	cfg      Config
	store    *Store
	identity atomic.Pointer[identity]
	history  *history
	opener   *opener

	started     time.Time
	lastSample  time.Time // when online time was last counted; watchOffline only
	weeklyTried time.Time // when sending the weekly summary was last tried; watchOffline only

	mu     sync.Mutex
	live   map[string]*live
	events []Event
	copies map[string][]Copy // backup copies per instance, newest first

	sessions  *sessions
	notifier  notifier
	setupCode string // printed in the log until the first account exists
	dummyHash []byte // compared against for unknown usernames
}

// New opens the data directory and prepares the manager.
func New(cfg Config) (*Manager, error) {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, err
	}
	st, err := openStore(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	cert, fp, err := loadOrCreateCert(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	m := &Manager{cfg: cfg, store: st, live: map[string]*live{}, sessions: newSessions(), started: time.Now(),
		history: openHistory(filepath.Join(cfg.DataDir, fileHistory))}
	m.opener = m.newOpener()
	m.identity.Store(&identity{cert, fp})
	if raw, err := os.ReadFile(filepath.Join(cfg.DataDir, "events.json")); err == nil {
		_ = json.Unmarshal(raw, &m.events)
	}
	m.loadCopies()
	m.dummyHash, _ = bcrypt.GenerateFromPassword([]byte(randomToken(16)), bcryptCost)
	noUsers := false
	st.View(func(d *Data) { noUsers = len(d.Users) == 0 })
	if noUsers {
		m.setupCode = randomCode(3)
		log.Printf("First-run setup code: %s (enter it on the welcome screen; a new code is made at every start until setup is done)", m.setupCode)
	}
	return m, nil
}

// Run starts the control port, poller and dashboard; it returns on error.
func (m *Manager) Run() error {
	errc := make(chan error, 2)
	go func() { errc <- m.serveControl() }()
	go func() { errc <- m.serveHTTP() }()
	go m.pollLoop()
	go m.watchOffline()
	go m.checkCopiesLoop()
	go m.historyLoop()
	log.Printf("control port %s, certificate fingerprint %s", m.cfg.ControlAddr, m.identity.Load().fingerprint)
	return <-errc
}

func (m *Manager) event(level, instance, text string) {
	m.addEvent(Event{Level: level, Instance: instance, Text: text})
}

// addEvent records an event. Callers must not hold the store lock: an
// event about an instance is linked to its ID here.
func (m *Manager) addEvent(e Event) {
	e.At = time.Now().UTC()
	if e.Instance != "" && e.InstID == "" {
		m.store.View(func(d *Data) {
			for _, in := range d.Instances {
				if in.Name == e.Instance {
					e.InstID = in.ID
				}
			}
		})
	}
	level, instance, text := e.Level, e.Instance, e.Text
	if e.User != "" {
		text += " (by " + e.User + ")"
	}
	m.mu.Lock()
	m.events = append(m.events, e)
	if len(m.events) > 500 {
		m.events = m.events[len(m.events)-500:]
	}
	raw, _ := json.Marshal(m.events)
	m.mu.Unlock()
	_ = os.WriteFile(filepath.Join(m.cfg.DataDir, "events.json"), raw, 0o600)
	log.Printf("[%s] %s %s", level, instance, text)
	m.queueNotify(e)
}

func (m *Manager) getLive(id string) *live {
	l := m.live[id]
	if l == nil {
		l = &live{}
		m.live[id] = l
	}
	return l
}

// ---- control port -------------------------------------------------------

func (m *Manager) serveControl() error {
	ln, err := tls.Listen("tcp", m.cfg.ControlAddr, m.controlTLS())
	if err != nil {
		return err
	}
	return m.serveControlOn(ln)
}

func (m *Manager) controlTLS() *tls.Config {
	return &tls.Config{
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return &m.identity.Load().cert, nil },
		MinVersion:     tls.VersionTLS12,
	}
}

// serveControlOn accepts connectors on an existing TLS listener.
func (m *Manager) serveControlOn(ln net.Listener) error {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return err
		}
		go m.handleConnector(conn)
	}
}

func (m *Manager) handleConnector(conn net.Conn) {
	remote := conn.RemoteAddr().String()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	sess, err := yamux.Server(conn, yamux.DefaultConfig())
	if err != nil {
		conn.Close()
		return
	}
	stream, err := sess.Accept()
	if err != nil {
		sess.Close()
		return
	}
	var hello proto.Hello
	if err := proto.Read(stream, &hello); err != nil {
		sess.Close()
		return
	}
	welcome, name := m.authorize(hello)
	_ = proto.Write(stream, welcome)
	stream.Close()
	if !welcome.OK {
		m.event("warning", "", "Connector refused from "+remote+": "+welcome.Error)
		time.Sleep(100 * time.Millisecond)
		sess.Close()
		return
	}
	_ = conn.SetDeadline(time.Time{})

	m.mu.Lock()
	l := m.getLive(hello.InstanceID)
	old := l.sess
	l.sess, l.since, l.remote = sess, time.Now().UTC(), remote
	l.connectorVersion, l.hostname, l.backupCopies, l.opening = hello.Version, hello.Hostname, hello.BackupCopies, hello.Opening
	m.mu.Unlock()
	if old != nil {
		old.Close()
	}
	m.event("info", name, "Connector connected from "+remote)
	go m.refresh(hello.InstanceID)

	<-sess.CloseChan()
	m.mu.Lock()
	if l.sess == sess {
		l.sess = nil
		m.mu.Unlock()
		m.event("warning", name, "Connector disconnected")
		return
	}
	m.mu.Unlock()
}

func (m *Manager) authorize(h proto.Hello) (proto.Welcome, string) {
	if h.Protocol != proto.ProtocolVersion {
		return proto.Welcome{Error: "connector and manager versions do not match; update both"}, ""
	}
	var w proto.Welcome
	var name string
	err := m.store.Update(func(d *Data) error {
		in := d.instance(h.InstanceID)
		if in == nil || in.Mode == "direct" {
			return errors.New("unknown instance (was it removed?)")
		}
		name = in.Name
		switch {
		case h.Code != "":
			if in.CodeHash == "" || time.Now().After(in.CodeExpires) {
				return errors.New("this connection key was already used or has expired")
			}
			if subtle.ConstantTimeCompare([]byte(hashToken(h.Code)), []byte(in.CodeHash)) != 1 {
				return errors.New("wrong connection key")
			}
			tok := randomToken(32)
			in.TokenHash, in.CodeHash, in.Enrolled = hashToken(tok), "", true
			if h.Mode == "app" || h.Mode == "docker" {
				in.Mode = h.Mode
			}
			w.Token = tok
		case h.Token != "":
			if in.TokenHash == "" || subtle.ConstantTimeCompare([]byte(hashToken(h.Token)), []byte(in.TokenHash)) != 1 {
				return errors.New("token revoked; create a new connection key")
			}
		default:
			return errors.New("no credentials")
		}
		return nil
	})
	if err != nil {
		return proto.Welcome{Error: err.Error()}, name
	}
	w.OK, w.Name = true, name
	if w.Token != "" {
		m.event("info", name, "Connector enrolled")
	}
	return w, name
}

// call sends one request to a connected connector.
func (m *Manager) call(id string, req proto.Request, timeout time.Duration) (*proto.Response, error) {
	m.mu.Lock()
	var sess *yamux.Session
	if l := m.live[id]; l != nil {
		sess = l.sess
	}
	m.mu.Unlock()
	if sess == nil {
		return nil, errors.New("instance is offline")
	}
	stream, err := sess.Open()
	if err != nil {
		return nil, err
	}
	defer stream.Close()
	_ = stream.SetDeadline(time.Now().Add(timeout))
	if err := proto.Write(stream, req); err != nil {
		return nil, err
	}
	var resp proto.Response
	if err := proto.Read(stream, &resp); err != nil {
		return nil, err
	}
	if !resp.OK {
		return &resp, errors.New(resp.Error)
	}
	return &resp, nil
}

// directClient returns a Home Assistant client for a direct-mode instance.
func (m *Manager) directClient(in Instance) (*ha.Client, error) {
	tok, err := m.store.open(in.EncToken)
	if err != nil {
		return nil, err
	}
	return ha.New(in.URL, tok), nil
}

// ---- polling ------------------------------------------------------------

func (m *Manager) pollLoop() {
	for {
		var every int
		var ids []string
		m.store.View(func(d *Data) {
			every = d.PollSeconds
			for _, in := range d.Instances {
				ids = append(ids, in.ID)
			}
		})
		for _, id := range ids {
			go m.refresh(id)
		}
		if every < 30 {
			every = 30
		}
		time.Sleep(time.Duration(every) * time.Second)
	}
}

// refresh fetches the current status of one instance.
func (m *Manager) refresh(id string) {
	var in Instance
	var found bool
	m.store.View(func(d *Data) {
		if p := d.instance(id); p != nil {
			in, found = *p, true
		}
	})
	if !found {
		return
	}
	var st *ha.Status
	var err error
	if in.Mode == "direct" {
		var c *ha.Client
		if c, err = m.directClient(in); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			st, err = c.Status(ctx)
			cancel()
		}
	} else {
		var resp *proto.Response
		if resp, err = m.call(id, proto.Request{Op: proto.OpStatus}, 100*time.Second); err == nil {
			st = resp.Status
		}
	}
	backupDays := 7
	m.store.View(func(d *Data) { backupDays = d.BackupDays })
	now := time.Now().In(m.zone())
	if err == nil && st != nil {
		m.history.addStatus(id, now, st)
	}
	var events []Event
	m.mu.Lock()
	l := m.getLive(id)
	if err != nil {
		if in.Mode == "direct" || l.sess != nil {
			l.lastError = err.Error()
		}
	} else if st != nil {
		broke, fixed := failedChanges(l.status, st)
		for _, e := range broke {
			text := fmt.Sprintf("Integration %s failed to set up (%s)", e.Title, strings.ReplaceAll(e.State, "_", " "))
			if e.Reason != "" {
				text += ": " + e.Reason
			}
			events = append(events, Event{Level: "error", Instance: in.Name, InstID: id, Text: text, Kind: kindIntegration})
		}
		for _, e := range fixed {
			events = append(events, Event{Level: "info", Instance: in.Name, InstID: id, Text: fmt.Sprintf("Integration %s works again", e.Title), Kind: kindIntegration})
		}
		if news := newUpdates(l.status, st); len(news) > 0 {
			events = append(events, Event{Level: "info", Instance: in.Name, InstID: id, Text: "New updates: " + strings.Join(news, ", "), Kind: kindUpdates})
		}
		if was, now, known := backupChange(l.status, st, backupDays, time.Now()); known && was != now {
			if now {
				events = append(events, Event{Level: "warning", Instance: in.Name, InstID: id, Kind: kindBackup,
					Text: fmt.Sprintf("No backup in the last %d days", backupDays)})
			} else {
				events = append(events, Event{Level: "info", Instance: in.Name, InstID: id, Text: "A new backup was made", Kind: kindBackup})
			}
		}
		events = append(events, healthChanges(l.status, st, in.Name, id)...)
		l.status, l.lastOK, l.lastError = st, time.Now().UTC(), ""
		m.autoCopy(in, l)
		if done, ok, failed := l.updateProgress(st, time.Now()); done {
			l.updating, l.updFrom, l.updChecks = time.Time{}, nil, 0
			if len(ok) > 0 {
				m.history.addUpdates(id, now, len(ok))
				events = append(events, Event{Level: "info", Instance: in.Name, InstID: id, Text: "Updated: " + strings.Join(ok, ", "), Kind: kindUpdateDone})
			}
			if len(failed) > 0 {
				events = append(events, Event{Level: "warning", Instance: in.Name, InstID: id, Text: "Not updated: " + strings.Join(failed, ", ") + ". Check the instance's logs.", Kind: kindUpdateDone})
			}
		}
	}
	autoCheck := false
	if st != nil && connectorBehind(in.Mode, l.connectorVersion, m.cfg.Version, st) && time.Since(l.autoChecked) > autoCheckEvery {
		l.autoChecked, autoCheck = time.Now(), true
	}
	m.mu.Unlock()
	for _, e := range events {
		m.addEvent(e)
	}
	if autoCheck {
		go m.autoCheck(id, in.Name)
	}
}

// install starts updates on an instance and refreshes a few times after.
func (m *Manager) install(id string, entityIDs []string, backup bool, by ...string) error {
	var in Instance
	var found bool
	m.store.View(func(d *Data) {
		if p := d.instance(id); p != nil {
			in, found = *p, true
		}
	})
	if !found {
		return errors.New("unknown instance")
	}
	if len(entityIDs) == 0 {
		return errors.New("select at least one update")
	}
	if in.Mode == "direct" {
		c, err := m.directClient(in)
		if err != nil {
			return err
		}
		go func() {
			if err := c.Install(context.Background(), entityIDs, backup); err != nil {
				m.addEvent(Event{Level: "error", Instance: in.Name, Text: "Update failed: " + err.Error(), Kind: kindUpdateDone})
			}
		}()
	} else if _, err := m.call(id, proto.Request{Op: proto.OpInstall, EntityIDs: entityIDs, Backup: backup}, 30*time.Second); err != nil {
		return err
	}
	m.mu.Lock()
	l := m.getLive(id)
	l.updating, l.updChecks, l.updFrom = time.Now().UTC(), 0, map[string]ha.Update{}
	for _, eid := range entityIDs {
		from := ha.Update{EntityID: eid, Title: eid}
		if l.status != nil {
			for _, u := range l.status.Updates {
				if u.EntityID == eid {
					from = u
				}
			}
		}
		l.updFrom[eid] = from
	}
	m.mu.Unlock()
	what := "update"
	if len(entityIDs) > 1 {
		what = "updates"
	}
	note := ""
	if backup {
		note = ", backup first"
	}
	e := Event{Level: "info", Instance: in.Name, Text: "Started " + itoa(len(entityIDs)) + " " + what + note}
	if len(by) == 2 {
		e.User, e.IP = by[0], by[1]
	}
	m.addEvent(e)
	started := l.updating
	go func() {
		running := func() bool {
			m.mu.Lock()
			defer m.mu.Unlock()
			return m.getLive(id).updating.Equal(started)
		}
		for _, d := range []time.Duration{20, 20, 20, 30, 30, 60, 60, 120, 180, 300, 600} {
			time.Sleep(d * time.Second)
			if !running() {
				return
			}
			m.refresh(id)
		}
		if running() {
			m.mu.Lock()
			l := m.getLive(id)
			l.updating, l.updFrom, l.updChecks = time.Time{}, nil, 0
			m.mu.Unlock()
			m.addEvent(Event{Level: "warning", Instance: in.Name, InstID: id, Text: "No word on the update after 24 minutes; check the instance", Kind: kindUpdateDone})
		}
	}()
	return nil
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
