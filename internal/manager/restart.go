package manager

// Restarting Home Assistant (also in safe mode) and rebooting the machine,
// on one instance or on several one after another, and waiting until each
// is back.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/MiranoVerhoef/HassFleet/internal/ha"
	"github.com/MiranoVerhoef/HassFleet/internal/proto"
)

// How long a restart may take before HassFleet calls it failed, and how
// often it looks in the meantime. Variables so tests can shorten them.
var (
	restartWait    = map[string]time.Duration{ha.RestartCore: 5 * time.Minute, ha.RestartSafeMode: 5 * time.Minute, ha.RestartHost: 10 * time.Minute}
	restartPoll    = 3 * time.Second
	restartMinDown = 90 * time.Second // back without being seen down: done after this long
)

var restartWhat = map[string]string{
	ha.RestartCore:     "Restart Home Assistant",
	ha.RestartSafeMode: "Restart Home Assistant in safe mode",
	ha.RestartHost:     "Reboot the machine",
}

var restartDone = map[string]string{
	ha.RestartCore:     "Home Assistant restarted",
	ha.RestartSafeMode: "Home Assistant restarted in safe mode",
	ha.RestartHost:     "Machine rebooted",
}

var restartAsked = map[string]string{
	ha.RestartCore:     "restarting Home Assistant",
	ha.RestartSafeMode: "restarting Home Assistant in safe mode",
	ha.RestartHost:     "rebooting the machine",
}

// restartView is what the web page shows while a restart runs or waits.
type restartView struct {
	Kind   string    `json:"kind"`
	Since  time.Time `json:"since"`
	Queued bool      `json:"queued,omitempty"`
}

// canRestart says why an instance cannot do this kind of restart now, or "".
// Call with m.mu held.
func canRestart(in Instance, l *live, kind string) string {
	if !ha.ValidRestart(kind) {
		return "unknown kind of restart"
	}
	online := l.sess != nil
	if in.Mode == "direct" {
		online = !l.lastOK.IsZero() && l.lastError == ""
	}
	switch {
	case !online || l.status == nil:
		return in.Name + " is offline"
	case !l.restartAt.IsZero() || l.restartQueued:
		return in.Name + " is already restarting"
	case !l.updating.IsZero():
		return in.Name + " is updating; it restarts by itself when needed"
	case kind == ha.RestartHost && l.status.InstallType != "Home Assistant OS" && l.status.InstallType != "Supervised":
		return in.Name + " runs " + orNone(l.status.InstallType) + "; only Home Assistant OS and Supervised can reboot the machine from Home Assistant"
	}
	return ""
}

// startRestart asks the instance to restart and marks it as restarting.
func (m *Manager) startRestart(in Instance, kind string) error {
	m.mu.Lock()
	l := m.getLive(in.ID)
	l.restartQueued = false
	if why := canRestart(in, l, kind); why != "" {
		l.restartKind = ""
		m.mu.Unlock()
		return errors.New(why)
	}
	l.restartKind, l.restartAt, l.restartSawDown = kind, time.Now().UTC(), false
	m.mu.Unlock()
	var err error
	if in.Mode == "direct" {
		var c *ha.Client
		if c, err = m.directClient(in); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			err = c.Restart(ctx, kind)
			cancel()
		}
	} else {
		var resp *proto.Response
		resp, err = m.call(in.ID, proto.Request{Op: proto.OpRestart, Restart: kind}, 100*time.Second)
		if resp != nil && resp.Error == "operation not allowed" {
			err = errors.New("update the HassFleet Connector on " + in.Name + " to 0.8.0 to restart it from here")
		}
	}
	if err != nil {
		m.mu.Lock()
		l.restartKind, l.restartAt = "", time.Time{}
		m.mu.Unlock()
	}
	return err
}

// waitRestart waits until a restarted instance answers again, and records
// how it went. It reports whether the instance came back.
func (m *Manager) waitRestart(in Instance, kind string) bool {
	m.mu.Lock()
	start := m.getLive(in.ID).restartAt
	m.mu.Unlock()
	deadline := start.Add(restartWait[kind])
	for {
		time.Sleep(restartPoll)
		m.refresh(in.ID)
		m.mu.Lock()
		l := m.getLive(in.ID)
		down := l.lastError != "" || (in.Mode != "direct" && l.sess == nil)
		if down {
			l.restartSawDown = true
		}
		back := !down && l.lastOK.After(start) && (l.restartSawDown || time.Since(start) >= restartMinDown)
		late := time.Now().After(deadline)
		if back || late {
			l.restartKind, l.restartAt = "", time.Time{}
		}
		m.mu.Unlock()
		switch {
		case back:
			m.addEvent(Event{Level: "info", Instance: in.Name, InstID: in.ID,
				Text: fmt.Sprintf("%s, back after %s", restartDone[kind], shortDuration(time.Since(start)))})
			return true
		case late:
			m.addEvent(Event{Level: "error", Instance: in.Name, InstID: in.ID, Kind: kindOffline,
				Text: fmt.Sprintf("Still not back %s after %s. Check it on the spot.", shortDuration(time.Since(start)), restartAsked[kind])})
			return false
		}
	}
}

// shortDuration says how long a restart took: "40 seconds", "3 minutes".
func shortDuration(d time.Duration) string {
	if d < 90*time.Second {
		return fmt.Sprintf("%d seconds", int(d.Round(time.Second).Seconds()))
	}
	return fmt.Sprintf("%d minutes", int(d.Round(time.Minute).Minutes()))
}

func lower(s string) string {
	if s == "" {
		return s
	}
	return string(s[0]+'a'-'A') + s[1:]
}

func (m *Manager) apiRestart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind string `json:"kind"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	in, _, ok := m.need(w, r, lvlUpdate)
	if !ok {
		return
	}
	if err := m.startRestart(in, req.Kind); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	m.audit(r, "info", in.Name, restartWhat[req.Kind])
	go m.waitRestart(in, req.Kind)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// apiRestartMany restarts several instances one after another: the next
// one starts when the one before is back, and a failure stops the rest.
func (m *Manager) apiRestartMany(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind string   `json:"kind"`
		IDs  []string `json:"ids"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.IDs) == 0 || len(req.IDs) > 200 {
		writeErr(w, http.StatusBadRequest, "choose the instances to restart")
		return
	}
	var list []Instance
	seen := map[string]bool{}
	for _, id := range req.IDs {
		in, _, found := m.findInstance(id)
		if !found || m.levelOf(r, id) < lvlUpdate {
			writeErr(w, http.StatusForbidden, "you may not restart one of these instances")
			return
		}
		if !seen[id] {
			seen[id] = true
			list = append(list, in)
		}
	}
	m.mu.Lock()
	for _, in := range list {
		if why := canRestart(in, m.getLive(in.ID), req.Kind); why != "" {
			m.mu.Unlock()
			writeErr(w, http.StatusBadRequest, why)
			return
		}
	}
	for _, in := range list {
		m.getLive(in.ID).restartQueued, m.getLive(in.ID).restartKind = true, req.Kind
	}
	m.mu.Unlock()
	for _, in := range list {
		m.audit(r, "info", in.Name, restartWhat[req.Kind]+" (one by one with other instances)")
	}
	go m.restartOneByOne(list, req.Kind)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) restartOneByOne(list []Instance, kind string) {
	for n, in := range list {
		err := m.startRestart(in, kind)
		if err == nil && m.waitRestart(in, kind) {
			continue
		}
		if err != nil {
			m.addEvent(Event{Level: "error", Instance: in.Name, InstID: in.ID, Text: "Could not " + lower(restartWhat[kind]) + ": " + err.Error()})
		}
		m.mu.Lock()
		var rest []string
		for _, o := range list[n+1:] {
			l := m.getLive(o.ID)
			l.restartQueued, l.restartKind = false, ""
			rest = append(rest, o.Name)
		}
		m.mu.Unlock()
		if len(rest) > 0 {
			m.addEvent(Event{Level: "warning", Text: "Stopped restarting one by one after " + in.Name + ". Not restarted: " + joinNames(rest)})
		}
		return
	}
}

func joinNames(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	out := names[0]
	for _, n := range names[1 : len(names)-1] {
		out += ", " + n
	}
	return out + " and " + names[len(names)-1]
}
