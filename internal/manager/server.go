package manager

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/BlameTheDNS/HassFleet/internal/enroll"
	"github.com/BlameTheDNS/HassFleet/internal/ha"
)

//go:embed web
var webFS embed.FS

// ---- helpers ------------------------------------------------------------

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func readJSON(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return errors.New("invalid request")
	}
	return nil
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ---- HTTP server --------------------------------------------------------

func (m *Manager) serveHTTP() error {
	srv := &http.Server{Addr: m.cfg.HTTPAddr, Handler: m.Handler(), ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 120 * time.Second, MaxHeaderBytes: 1 << 16}
	return srv.ListenAndServe()
}

// Handler returns the dashboard and API handler.
// staticTag changes each time HassFleet starts, so a new program never
// serves files the browser kept from the one before.
var staticTag = strconv.FormatInt(time.Now().UnixNano(), 36)

func (m *Manager) Handler() http.Handler {
	mux := http.NewServeMux()
	static, _ := fs.Sub(webFS, "web")
	files := http.FileServer(http.FS(static))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && !strings.Contains(r.URL.Path, ".") {
			r.URL.Path = "/"
		}
		// The browser checks with HassFleet before it uses a stored copy, so
		// the page is never older than the running program.
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("ETag", `"`+staticTag+r.URL.Path+`"`)
		files.ServeHTTP(w, r)
	})

	mux.HandleFunc("GET /api/state", m.apiState)
	mux.HandleFunc("POST /api/setup/admin", m.apiSetupAdmin)
	mux.HandleFunc("POST /api/setup/restore", m.apiSetupRestore)
	mux.HandleFunc("POST /api/login", m.apiLogin)
	mux.HandleFunc("POST /api/login/mfa", m.apiLoginMFA)
	mux.HandleFunc("POST /api/login/passkey/begin", m.apiPasskeyLoginBegin)
	mux.HandleFunc("POST /api/login/passkey/finish", m.apiPasskeyLoginFinish)
	mux.HandleFunc("POST /api/logout", m.apiLogout)
	mux.HandleFunc("POST /api/2fa/begin", m.apiTOTPBegin)
	mux.HandleFunc("POST /api/2fa/confirm", m.apiTOTPConfirm)

	mux.HandleFunc("GET /api/security", m.guard(m.apiSecurity))
	mux.HandleFunc("POST /api/security/recovery", m.guard(m.apiRecoveryCodes))
	mux.HandleFunc("POST /api/security/logout-others", m.guard(m.apiLogoutOthers))
	mux.HandleFunc("POST /api/passkeys/begin", m.guard(m.apiPasskeyRegisterBegin))
	mux.HandleFunc("POST /api/passkeys/finish", m.guard(m.apiPasskeyRegisterFinish))
	mux.HandleFunc("DELETE /api/passkeys/{id}", m.guard(m.apiPasskeyDelete))

	mux.HandleFunc("POST /api/invite/check", m.apiInviteCheck)
	mux.HandleFunc("POST /api/invite/accept", m.apiInviteAccept)

	mux.HandleFunc("POST /api/setup/address", m.admin(m.apiSetupAddress))
	mux.HandleFunc("POST /api/setup/finish", m.admin(m.apiSetupFinish))
	mux.HandleFunc("GET /api/settings", m.guard(m.apiGetSettings))
	mux.HandleFunc("PUT /api/settings", m.admin(m.apiPutSettings))
	mux.HandleFunc("PUT /api/settings/open", m.admin(m.apiOpenDomain))
	mux.HandleFunc("POST /api/self-backup", m.admin(m.apiSelfBackup))
	mux.HandleFunc("GET /api/notify", m.admin(m.apiGetNotify))
	mux.HandleFunc("PUT /api/notify", m.admin(m.apiPutNotify))
	mux.HandleFunc("POST /api/notify/test", m.admin(m.apiTestNotify))
	mux.HandleFunc("PUT /api/notify/weekly", m.admin(m.apiPutWeekly))
	mux.HandleFunc("POST /api/notify/weekly", m.admin(m.apiSendWeekly))
	mux.HandleFunc("GET /api/notify/services", m.admin(m.apiNotifyServices))

	mux.HandleFunc("GET /api/users", m.admin(m.apiListUsers))
	mux.HandleFunc("PATCH /api/users/{id}", m.admin(m.apiUpdateUser))
	mux.HandleFunc("DELETE /api/users/{id}", m.admin(m.apiDeleteUser))
	mux.HandleFunc("POST /api/users/{id}/reset", m.admin(m.apiResetUser))
	mux.HandleFunc("POST /api/invites", m.admin(m.apiCreateInvite))
	mux.HandleFunc("DELETE /api/invites/{id}", m.admin(m.apiDeleteInvite))
	mux.HandleFunc("GET /api/groups", m.guard(m.apiListGroups))
	mux.HandleFunc("POST /api/groups", m.admin(m.apiAddGroup))
	mux.HandleFunc("PATCH /api/groups/{id}", m.admin(m.apiRenameGroup))
	mux.HandleFunc("DELETE /api/groups/{id}", m.admin(m.apiDeleteGroup))
	mux.HandleFunc("POST /api/password", m.guard(m.apiPassword))
	mux.HandleFunc("GET /api/events", m.guard(m.apiEvents))

	mux.HandleFunc("GET /api/instances", m.guard(m.apiListInstances))
	mux.HandleFunc("POST /api/instances", m.guard(m.apiAddInstance))
	mux.HandleFunc("GET /api/instances/{id}", m.guard(m.apiGetInstance))
	mux.HandleFunc("PATCH /api/instances/{id}", m.guard(m.apiRenameInstance))
	mux.HandleFunc("POST /api/instances/{id}/skip", m.guard(m.apiSkip))
	mux.HandleFunc("PUT /api/instances/{id}/token", m.guard(m.apiInstanceToken))
	mux.HandleFunc("POST /api/instances/{id}/restart", m.guard(m.apiRestart))
	mux.HandleFunc("POST /api/restart", m.guard(m.apiRestartMany))
	mux.HandleFunc("POST /api/instances/{id}/backup", m.guard(m.apiBackup))
	mux.HandleFunc("POST /api/backup", m.guard(m.apiBackupMany))
	mux.HandleFunc("PUT /api/instances/{id}/copy-backups", m.guard(m.apiCopyBackups))
	mux.HandleFunc("GET /api/instances/{id}/copies/{backup}", m.guard(m.apiDownloadCopy))
	mux.HandleFunc("GET /api/instances/{id}/logs", m.guard(m.apiLogs))
	mux.HandleFunc("GET /api/instances/{id}/history", m.guard(m.apiHistory))
	mux.HandleFunc("POST /api/instances/{id}/open", m.guard(m.apiOpen))
	mux.HandleFunc("PUT /api/instances/{id}/open", m.guard(m.apiOpenSwitch))
	mux.HandleFunc("DELETE /api/instances/{id}/open", m.guard(m.apiOpenClose))
	mux.HandleFunc("DELETE /api/instances/{id}", m.guard(m.apiDeleteInstance))
	mux.HandleFunc("POST /api/instances/{id}/key", m.guard(m.apiNewKey))
	mux.HandleFunc("POST /api/instances/{id}/refresh", m.guard(m.apiRefresh))
	mux.HandleFunc("POST /api/instances/{id}/install", m.guard(m.apiInstall))

	return m.byHost(securityHeaders(mux))
}

// securityHeaders adds browser protections to every response.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src https://fonts.gstatic.com; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'")
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
		if secureRequest(r) {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// ---- setup & login ------------------------------------------------------

func (m *Manager) apiState(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"version": m.cfg.Version}
	m.store.View(func(d *Data) {
		out["setup_done"] = d.SetupDone
		out["setup_step"] = d.SetupStep
		out["has_admin"] = len(d.Users) > 0
	})
	ss, _ := m.sessionFor(r)
	in := ss != nil && ss.state == stateFull
	out["logged_in"] = in
	if ss != nil {
		out["auth_state"] = ss.state
		m.store.View(func(d *Data) {
			if u := d.userByID(ss.userID); u != nil {
				out["user"] = map[string]string{"username": u.Username, "role": u.Role}
			}
		})
	}
	if in {
		m.store.View(func(d *Data) { out["public_address"] = d.PublicAddress })
		out["fingerprint"] = m.identity.Load().fingerprint
		_, port, _ := net.SplitHostPort(m.cfg.ControlAddr)
		out["control_port"] = port
	}
	writeJSON(w, http.StatusOK, out)
}

func (m *Manager) apiSetupAdmin(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-HassFleet") != "1" {
		writeErr(w, http.StatusForbidden, "missing request header")
		return
	}
	var req struct {
		SetupCode string `json:"setup_code"`
		Username  string `json:"username"`
		Password  string `json:"password"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ip := clientIP(r)
	if m.tooManyAttempts(ip, "") {
		writeErr(w, http.StatusTooManyRequests, "too many attempts; wait a few minutes")
		return
	}
	if m.setupCode == "" || subtle.ConstantTimeCompare([]byte(normCode(req.SetupCode)), []byte(normCode(m.setupCode))) != 1 {
		m.sessions.fail(lockKeysIP(ip))
		writeErr(w, http.StatusUnauthorized, "the setup code is not right; find it in the HassFleet log")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" || len(req.Username) > 40 {
		writeErr(w, http.StatusBadRequest, "choose a username of 1 to 40 characters")
		return
	}
	if err := validPassword(req.Password); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcryptCost)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var u *User
	err = m.store.Update(func(d *Data) error {
		if len(d.Users) > 0 {
			return errors.New("an account already exists; log in instead")
		}
		u = newUser(req.Username, string(hash), "admin")
		d.Users, d.SetupStep = []*User{u}, 1
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	m.setupCode = ""
	setSessionCookie(w, r, m.sessions.create(u.ID, stateEnroll, ip))
	m.addEvent(Event{Level: "info", Text: "Admin account created", User: u.Username, IP: ip})
	writeJSON(w, http.StatusOK, map[string]string{"next": "enroll"})
}

// validAddress cleans up the address connectors dial. A missing port gets
// defaultPort, and a pasted URL loses its scheme and path.
func validAddress(a, defaultPort string) (string, error) {
	a = strings.TrimSpace(a)
	a = strings.TrimPrefix(strings.TrimPrefix(a, "https://"), "http://")
	if i := strings.IndexAny(a, "/?#"); i >= 0 {
		a = a[:i]
	}
	if a == "" {
		return "", errors.New("enter a domain or IP address, e.g. hassfleet.example.com")
	}
	if _, _, err := net.SplitHostPort(a); err != nil && defaultPort != "" {
		a = net.JoinHostPort(strings.Trim(a, "[]"), defaultPort)
	}
	host, port, err := net.SplitHostPort(a)
	if err != nil || host == "" || port == "" || strings.ContainsAny(host, " \t") {
		return "", errors.New("enter a domain or IP address, optionally with a port, e.g. hassfleet.example.com:7443")
	}
	return a, nil
}

func (m *Manager) controlPort() string {
	_, port, _ := net.SplitHostPort(m.cfg.ControlAddr)
	return port
}

func (m *Manager) apiSetupAddress(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PublicAddress string `json:"public_address"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	addr, err := validAddress(req.PublicAddress, m.controlPort())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	_ = m.store.Update(func(d *Data) error {
		d.PublicAddress = addr
		if d.SetupStep < 2 {
			d.SetupStep = 2
		}
		return nil
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) apiSetupFinish(w http.ResponseWriter, r *http.Request) {
	_ = m.store.Update(func(d *Data) error { d.SetupDone, d.SetupStep = true, 3; return nil })
	m.audit(r, "info", "", "Setup finished")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) apiGetSettings(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"version": m.cfg.Version, "username": currentUser(r).Name}
	if m.isAdmin(r) {
		out["fingerprint"] = m.identity.Load().fingerprint
		m.store.View(func(d *Data) {
			out["public_address"] = d.PublicAddress
			out["poll_seconds"] = d.PollSeconds
			out["backup_days"] = d.BackupDays
			out["keep_copies"] = d.KeepCopies
			out["self_backup_at"] = d.SelfBackupAt
			out["open_domain"] = d.OpenDomain
			if d.OpenDomain != "" {
				out["open_test"] = openAddress(d.OpenDomain, openTestName) + openPath + "test"
			}
		})
		count, size := 0, int64(0)
		m.mu.Lock()
		for _, list := range m.copies {
			for _, c := range list {
				count, size = count+1, size+c.Size
			}
		}
		m.mu.Unlock()
		out["copies"], out["copies_size"] = count, size
		if free, total, err := diskSpace(m.cfg.DataDir); err == nil {
			out["disk_free"], out["disk_total"] = free, total
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (m *Manager) apiPutSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PublicAddress string `json:"public_address"`
		PollSeconds   int    `json:"poll_seconds"`
		BackupDays    int    `json:"backup_days"`
		KeepCopies    int    `json:"keep_copies"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	addr, err := validAddress(req.PublicAddress, m.controlPort())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.PollSeconds < 30 || req.PollSeconds > 3600 {
		writeErr(w, http.StatusBadRequest, "check interval must be between 30 and 3600 seconds")
		return
	}
	if req.BackupDays < 1 || req.BackupDays > 90 {
		writeErr(w, http.StatusBadRequest, "backup warning must be between 1 and 90 days")
		return
	}
	if req.KeepCopies == 0 {
		req.KeepCopies = m.keepCopies()
	}
	if req.KeepCopies < 1 || req.KeepCopies > maxKeepCopies {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("keep between 1 and %d backup copies per instance", maxKeepCopies))
		return
	}
	_ = m.store.Update(func(d *Data) error {
		d.PublicAddress, d.PollSeconds, d.BackupDays, d.KeepCopies = addr, req.PollSeconds, req.BackupDays, req.KeepCopies
		return nil
	})
	m.pruneCopies(req.KeepCopies)
	m.audit(r, "info", "", fmt.Sprintf("Settings changed: connector address %s, check every %ds, backup warning after %d days, keep %d backup copies", addr, req.PollSeconds, req.BackupDays, req.KeepCopies))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) apiEvents(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	visible, visibleName := map[string]bool{}, map[string]bool{}
	if u.Role != "admin" {
		m.store.View(func(d *Data) {
			me := d.userByID(u.ID)
			for _, in := range d.Instances {
				if d.level(me, in) > lvlNone {
					visible[in.ID], visibleName[in.Name] = true, true
				}
			}
		})
	}
	m.mu.Lock()
	out := make([]Event, 0, len(m.events))
	for i := len(m.events) - 1; i >= 0; i-- {
		e := m.events[i]
		// Others see events of their instances and their own actions.
		// Events from before 0.3.0 carry only the instance name.
		if u.Role == "admin" || (e.InstID != "" && visible[e.InstID]) || (e.InstID == "" && e.Instance != "" && visibleName[e.Instance]) ||
			(e.InstID == "" && e.Instance == "" && e.User == u.Name) {
			out = append(out, e)
		}
	}
	m.mu.Unlock()
	writeJSON(w, http.StatusOK, out)
}

// ---- instances ----------------------------------------------------------

type instanceView struct {
	ID               string       `json:"id"`
	Name             string       `json:"name"`
	Mode             string       `json:"mode"`
	Enrolled         bool         `json:"enrolled"`
	URL              string       `json:"url,omitempty"`
	OpenURL          string       `json:"open_url,omitempty"`
	Online           bool         `json:"online"`
	Since            *time.Time   `json:"since,omitempty"`
	LastOK           *time.Time   `json:"last_ok,omitempty"`
	LastError        string       `json:"last_error,omitempty"`
	Updating         bool         `json:"updating"`
	Restarting       *restartView `json:"restarting,omitempty"`
	BackingUp        *backupView  `json:"backing_up,omitempty"`
	Copying          bool         `json:"copying,omitempty"`
	CopyBackups      bool         `json:"copy_backups"`
	CopiesAllowed    bool         `json:"copies_allowed"` // the connector's owner allows copies
	Copies           []Copy       `json:"copies"`
	ConnectorVersion string       `json:"connector_version,omitempty"`
	Hostname         string       `json:"hostname,omitempty"`
	Remote           string       `json:"remote,omitempty"`
	Status           *ha.Status   `json:"status,omitempty"`
	BackupOverdue    bool         `json:"backup_overdue"`
	Open             *openView    `json:"open,omitempty"` // for people who may manage it
	Group            string       `json:"group,omitempty"`
	Access           string       `json:"access"` // the caller's level: view, update, manage
}

func (m *Manager) view(in Instance, backupDays, level int) instanceView {
	v := instanceView{ID: in.ID, Name: in.Name, Mode: in.Mode, Enrolled: in.Enrolled, URL: in.URL, OpenURL: in.OpenURL, Group: in.Group, Access: levelName[level],
		CopyBackups: in.CopyBackups, CopiesAllowed: in.Mode == "direct"}
	m.mu.Lock()
	defer m.mu.Unlock()
	v.Copies = append([]Copy{}, m.copies[in.ID]...)
	l := m.live[in.ID]
	if level >= lvlManage && in.Mode != "direct" {
		v.Open = m.openViewOf(in, l != nil && l.sess != nil && l.opening)
	}
	if l == nil {
		return v
	}
	if in.Mode == "direct" {
		v.Online = !l.lastOK.IsZero() && l.lastError == ""
	} else {
		v.Online = l.sess != nil
		if !l.since.IsZero() {
			t := l.since
			v.Since = &t
		}
	}
	if !l.lastOK.IsZero() {
		t := l.lastOK
		v.LastOK = &t
	}
	v.LastError, v.Status = l.lastError, l.status
	v.Updating = !l.updating.IsZero()
	if !l.restartAt.IsZero() || l.restartQueued {
		v.Restarting = &restartView{Kind: l.restartKind, Since: l.restartAt, Queued: l.restartQueued}
	}
	if !l.backupAt.IsZero() || l.backupQueued {
		v.BackingUp = &backupView{Kind: l.backupKind, Since: l.backupAt, Queued: l.backupQueued, Copy: l.backupCopy}
	}
	v.Copying = l.copying != ""
	if in.Mode != "direct" {
		v.CopiesAllowed = l.backupCopies
	}
	v.ConnectorVersion, v.Hostname, v.Remote = l.connectorVersion, l.hostname, l.remote
	if s := l.status; s != nil && s.Backup.Available {
		v.BackupOverdue = s.Backup.LastBackup == nil || time.Since(*s.Backup.LastBackup) > time.Duration(backupDays)*24*time.Hour
	}
	return v
}

func (m *Manager) apiListInstances(w http.ResponseWriter, r *http.Request) {
	var list []Instance
	var levels []int
	var days int
	m.store.View(func(d *Data) {
		days = d.BackupDays
		me := d.userByID(currentUser(r).ID)
		for _, in := range d.Instances {
			if lv := d.level(me, in); lv > lvlNone {
				list, levels = append(list, *in), append(levels, lv)
			}
		}
	})
	out := make([]instanceView, 0, len(list))
	for i, in := range list {
		out = append(out, m.view(in, days, levels[i]))
	}
	writeJSON(w, http.StatusOK, out)
}

func (m *Manager) findInstance(id string) (Instance, int, bool) {
	var in Instance
	var days int
	var ok bool
	m.store.View(func(d *Data) {
		days = d.BackupDays
		if p := d.instance(id); p != nil {
			in, ok = *p, true
		}
	})
	return in, days, ok
}

// levelOf is the caller's current level on an instance.
func (m *Manager) levelOf(r *http.Request, id string) int {
	lv := lvlNone
	m.store.View(func(d *Data) { lv = d.level(d.userByID(currentUser(r).ID), d.instance(id)) })
	return lv
}

func (m *Manager) apiGetInstance(w http.ResponseWriter, r *http.Request) {
	in, days, ok := m.need(w, r, lvlView)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, m.view(in, days, m.levelOf(r, in.ID)))
}

// newCode gives the instance a fresh one-time enrollment code and returns
// the connection key, or an error when no public address is set yet.
func (m *Manager) newCode(d *Data, in *Instance) (string, error) {
	if d.PublicAddress == "" {
		return "", errors.New("set the connector address first (Settings)")
	}
	code := randomToken(24)
	in.CodeHash, in.CodeExpires = hashToken(code), time.Now().Add(7*24*time.Hour)
	return enroll.Key{Address: d.PublicAddress, Fingerprint: m.identity.Load().fingerprint, InstanceID: in.ID, Code: code}.Encode(), nil
}

func (m *Manager) apiAddInstance(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name  string `json:"name"`
		Mode  string `json:"mode"`
		URL   string `json:"url"`
		Token string `json:"token"`
		Group string `json:"group"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len(req.Name) > 60 {
		writeErr(w, http.StatusBadRequest, "give the instance a name (up to 60 characters)")
		return
	}
	allowed := false
	m.store.View(func(d *Data) {
		me := d.userByID(currentUser(r).ID)
		allowed = me != nil && (me.Role == "admin" || (req.Group != "" && d.group(req.Group) != nil && d.groupLevel(me, req.Group) >= lvlManage))
	})
	if !allowed {
		writeErr(w, http.StatusForbidden, "you may only add instances to a group you manage")
		return
	}
	in := &Instance{ID: randomToken(9), Name: req.Name, Mode: req.Mode, Created: time.Now().UTC(), Group: req.Group}
	switch req.Mode {
	case "app", "docker":
	case "direct":
		c := ha.New(req.URL, strings.TrimSpace(req.Token))
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		_, err := c.Check(ctx)
		cancel()
		if err != nil {
			writeErr(w, http.StatusBadRequest, "could not connect: "+err.Error())
			return
		}
		if err := needAdminToken(r.Context(), c); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		in.URL, in.EncToken, in.Enrolled = c.BaseURL, m.store.seal(strings.TrimSpace(req.Token)), true
	default:
		writeErr(w, http.StatusBadRequest, "choose how this instance connects")
		return
	}
	var key string
	err := m.store.Update(func(d *Data) error {
		if in.Group != "" && d.group(in.Group) == nil {
			return errors.New("unknown group")
		}
		for _, other := range d.Instances {
			if strings.EqualFold(other.Name, in.Name) {
				return errors.New("an instance with this name already exists")
			}
		}
		if in.Mode != "direct" {
			var err error
			if key, err = m.newCode(d, in); err != nil {
				return err
			}
		}
		d.Instances = append(d.Instances, in)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	m.audit(r, "info", in.Name, "Instance added ("+in.Mode+")")
	if in.Mode == "direct" {
		go m.refresh(in.ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": in.ID, "connection_key": key})
}

func (m *Manager) apiNewKey(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := m.need(w, r, lvlManage); !ok {
		return
	}
	id := r.PathValue("id")
	var key, name string
	err := m.store.Update(func(d *Data) error {
		in := d.instance(id)
		if in == nil {
			return errors.New("unknown instance")
		}
		name = in.Name
		if in.Mode == "direct" {
			return errors.New("direct instances do not use a connection key")
		}
		var err error
		key, err = m.newCode(d, in)
		return err
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	m.audit(r, "info", name, "New connection key made")
	writeJSON(w, http.StatusOK, map[string]string{"connection_key": key})
}

// apiRenameInstance renames an instance (manage) and/or moves it to
// another group (admin only, since that changes who can see it).
func (m *Manager) apiRenameInstance(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    *string `json:"name"`
		Group   *string `json:"group"`
		OpenURL *string `json:"open_url"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, _, ok := m.need(w, r, lvlManage); !ok {
		return
	}
	if req.Group != nil && !m.isAdmin(r) {
		writeErr(w, http.StatusForbidden, "only an admin can move instances between groups")
		return
	}
	var name string
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
		if name == "" || len(name) > 60 {
			writeErr(w, http.StatusBadRequest, "name must be 1 to 60 characters")
			return
		}
	}
	if req.OpenURL != nil {
		u := strings.TrimRight(strings.TrimSpace(*req.OpenURL), "/")
		if u != "" && !validOpenURL(u) {
			writeErr(w, http.StatusBadRequest, "enter an address that starts with http:// or https://")
			return
		}
		req.OpenURL = &u
	}
	var old, oldGroup, newGroup string
	moved, opened := false, false
	err := m.store.Update(func(d *Data) error {
		in := d.instance(r.PathValue("id"))
		if in == nil {
			return errors.New("unknown instance")
		}
		if req.Group != nil && *req.Group != "" && d.group(*req.Group) == nil {
			return errors.New("unknown group")
		}
		old = in.Name
		if req.Name != nil {
			for _, o := range d.Instances {
				if o != in && strings.EqualFold(o.Name, name) {
					return errors.New("another instance already has that name")
				}
			}
			in.Name = name
		}
		if req.Group != nil && *req.Group != in.Group {
			if g := d.group(in.Group); g != nil {
				oldGroup = g.Name
			}
			if g := d.group(*req.Group); g != nil {
				newGroup = g.Name
			}
			in.Group, moved = *req.Group, true
		}
		if req.OpenURL != nil && *req.OpenURL != in.OpenURL {
			in.OpenURL, opened = *req.OpenURL, true
		}
		name = in.Name
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if opened {
		m.audit(r, "info", name, "Home Assistant address set to "+orNone(*req.OpenURL))
	}
	if old != name {
		m.audit(r, "info", name, fmt.Sprintf("Renamed from %q", old))
	}
	if moved {
		label := func(s string) string {
			if s == "" {
				return "no group"
			}
			return fmt.Sprintf("%q", s)
		}
		m.audit(r, "info", name, fmt.Sprintf("Moved from %s to %s", label(oldGroup), label(newGroup)))
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) apiDeleteInstance(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := m.need(w, r, lvlManage); !ok {
		return
	}
	id := r.PathValue("id")
	var name string
	err := m.store.Update(func(d *Data) error {
		for i, in := range d.Instances {
			if in.ID == id {
				name = in.Name
				d.Instances = append(d.Instances[:i], d.Instances[i+1:]...)
				return nil
			}
		}
		return errors.New("unknown instance")
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	m.mu.Lock()
	if l := m.live[id]; l != nil && l.sess != nil {
		l.sess.Close()
	}
	delete(m.live, id)
	m.mu.Unlock()
	m.removeCopies(id)
	m.history.remove(id)
	u := currentUser(r)
	m.addEvent(Event{Level: "info", Instance: name, InstID: id, Text: "Instance removed", User: u.Name, IP: clientIP(r)})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) apiRefresh(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, _, ok := m.need(w, r, lvlUpdate); !ok {
		return
	}
	// Ask Home Assistant to look for new versions first; a failure there
	// still lets the status be read.
	note := ""
	if err := m.checkUpdates(id); err != nil {
		note = err.Error()
	}
	m.refresh(id)
	m.refreshSoon(id)
	in, days, _ := m.findInstance(id)
	m.audit(r, "info", in.Name, "Checked for updates")
	writeJSON(w, http.StatusOK, struct {
		instanceView
		CheckNote string `json:"check_note,omitempty"`
	}{m.view(in, days, m.levelOf(r, id)), note})
}

// errNotAdminToken is the answer to a token of a user who is not an
// administrator.
var errNotAdminToken = errors.New("this token belongs to a Home Assistant user who is not an administrator. Log in to Home Assistant as an administrator, create the token there and paste that one: without that, Home Assistant does not show HassFleet the repairs and the logs")

// needAdminToken refuses a token whose user is not an administrator. When
// Home Assistant cannot be asked, the token is accepted.
func needAdminToken(ctx context.Context, c *ha.Client) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if admin, err := c.IsAdmin(ctx); err == nil && !admin {
		return errNotAdminToken
	}
	return nil
}

// apiInstanceToken replaces the access token of a direct instance, after
// checking that it works and belongs to an administrator.
func (m *Manager) apiInstanceToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	in, _, ok := m.need(w, r, lvlManage)
	if !ok {
		return
	}
	if in.Mode != "direct" {
		writeErr(w, http.StatusBadRequest, "only a direct connection has its token in HassFleet; a connector has its own")
		return
	}
	tok := strings.TrimSpace(req.Token)
	if tok == "" || len(tok) > 1000 {
		writeErr(w, http.StatusBadRequest, "paste a long-lived access token")
		return
	}
	c := ha.New(in.URL, tok)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	_, err := c.Check(ctx)
	cancel()
	if err != nil {
		writeErr(w, http.StatusBadRequest, "could not connect with this token: "+err.Error())
		return
	}
	if err := needAdminToken(r.Context(), c); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := m.store.Update(func(d *Data) error {
		x := d.instance(in.ID)
		if x == nil {
			return errors.New("unknown instance")
		}
		x.EncToken = m.store.seal(tok)
		return nil
	}); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	m.audit(r, "info", in.Name, "Access token replaced")
	m.refresh(in.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func validOpenURL(u string) bool {
	p, err := url.Parse(u)
	return err == nil && len(u) <= 300 && (p.Scheme == "http" || p.Scheme == "https") && p.Host != "" && p.User == nil
}

func orNone(s string) string {
	if s == "" {
		return "automatic"
	}
	return s
}

func (m *Manager) apiSkip(w http.ResponseWriter, r *http.Request) {
	var req struct {
		EntityIDs []string `json:"entity_ids"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	in, _, ok := m.need(w, r, lvlUpdate)
	if !ok {
		return
	}
	if err := m.skip(in, req.EntityIDs); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	what := "an update"
	if len(req.EntityIDs) > 1 {
		what = itoa(len(req.EntityIDs)) + " updates"
	}
	m.audit(r, "info", in.Name, "Skipped "+what)
	m.refresh(in.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) apiInstall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		EntityIDs []string `json:"entity_ids"`
		Backup    bool     `json:"backup"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, _, ok := m.need(w, r, lvlUpdate); !ok {
		return
	}
	u := currentUser(r)
	if err := m.install(r.PathValue("id"), req.EntityIDs, req.Backup, u.Name, clientIP(r)); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
