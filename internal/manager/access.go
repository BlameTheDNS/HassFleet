package manager

// Users, instance groups, rights and invite links.
//
// An admin can do everything. Other users get a level per group or per
// instance: view, update (install updates, check now) or manage (also
// rename, connection keys, remove, add instances to the group). The highest
// level that applies to an instance wins. Instances a user has no level for
// do not exist as far as that user can tell.

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	lvlNone = iota
	lvlView
	lvlUpdate
	lvlManage
)

var levelName = [...]string{"", "view", "update", "manage"}

func parseLevel(s string) int {
	for i, n := range levelName {
		if i > 0 && n == s {
			return i
		}
	}
	return lvlNone
}

// Group is a set of instances, e.g. "Family" or "Customers". An instance is
// in at most one group.
type Group struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Created time.Time `json:"created"`
}

// Grant gives a level on one group or one instance.
type Grant struct {
	Group    string `json:"group,omitempty"`
	Instance string `json:"instance,omitempty"`
	Level    string `json:"level"`
}

// Invite is a one-time link to create an account, or (with UserID) to set a
// new password and authenticator for an existing account.
type Invite struct {
	ID        string    `json:"id"`
	TokenHash string    `json:"token_hash"`
	UserID    string    `json:"user_id,omitempty"`
	Role      string    `json:"role,omitempty"`
	Access    []Grant   `json:"access,omitempty"`
	Created   time.Time `json:"created"`
	Expires   time.Time `json:"expires"`
	By        string    `json:"by"`
}

const inviteTTL = 48 * time.Hour

func (d *Data) group(id string) *Group {
	for _, g := range d.Groups {
		if g.ID == id {
			return g
		}
	}
	return nil
}

// level is what u may do with in.
func (d *Data) level(u *User, in *Instance) int {
	if u == nil || in == nil {
		return lvlNone
	}
	if u.Role == "admin" {
		return lvlManage
	}
	best := lvlNone
	for _, g := range u.Access {
		if (g.Instance != "" && g.Instance == in.ID) || (g.Group != "" && g.Group == in.Group) {
			best = max(best, parseLevel(g.Level))
		}
	}
	return best
}

// groupLevel is the level u has on a whole group.
func (d *Data) groupLevel(u *User, groupID string) int {
	if u == nil {
		return lvlNone
	}
	if u.Role == "admin" {
		return lvlManage
	}
	best := lvlNone
	for _, g := range u.Access {
		if g.Group != "" && g.Group == groupID {
			best = max(best, parseLevel(g.Level))
		}
	}
	return best
}

func (d *Data) admins() int {
	n := 0
	for _, u := range d.Users {
		if u.Role == "admin" {
			n++
		}
	}
	return n
}

func (d *Data) pruneInvites(now time.Time) {
	keep := d.Invites[:0]
	for _, iv := range d.Invites {
		if now.Before(iv.Expires) {
			keep = append(keep, iv)
		}
	}
	d.Invites = keep
}

// cleanAccess checks grants against existing groups and instances, drops
// empty ones and keeps the highest level per target.
func (d *Data) cleanAccess(in []Grant) ([]Grant, error) {
	best := map[Grant]int{}
	for _, g := range in {
		lv := parseLevel(g.Level)
		if g.Level == "" || g.Level == "none" {
			continue
		}
		if lv == lvlNone {
			return nil, fmt.Errorf("unknown level %q", g.Level)
		}
		key := Grant{Group: g.Group, Instance: g.Instance}
		switch {
		case g.Group != "" && g.Instance == "":
			if d.group(g.Group) == nil {
				return nil, errors.New("unknown group")
			}
		case g.Instance != "" && g.Group == "":
			if d.instance(g.Instance) == nil {
				return nil, errors.New("unknown instance")
			}
		default:
			return nil, errors.New("each right is for one group or one instance")
		}
		best[key] = max(best[key], lv)
	}
	out := make([]Grant, 0, len(best))
	for k, lv := range best {
		k.Level = levelName[lv]
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Group != out[j].Group {
			return out[i].Group > out[j].Group // groups first
		}
		return out[i].Instance < out[j].Instance
	})
	return out, nil
}

// ---- request helpers ----------------------------------------------------

// admin wraps a handler that only admins may use.
func (m *Manager) admin(h http.HandlerFunc) http.HandlerFunc {
	return m.guard(func(w http.ResponseWriter, r *http.Request) {
		if currentUser(r).Role != "admin" {
			writeErr(w, http.StatusForbidden, "only an admin can do this")
			return
		}
		h(w, r)
	})
}

func (m *Manager) isAdmin(r *http.Request) bool { return currentUser(r).Role == "admin" }

// need loads the instance in the path and checks the caller's level. An
// instance the caller may not see answers as unknown.
func (m *Manager) need(w http.ResponseWriter, r *http.Request, want int) (Instance, int, bool) {
	id := r.PathValue("id")
	var in Instance
	var lv, days int
	m.store.View(func(d *Data) {
		days = d.BackupDays
		if p := d.instance(id); p != nil {
			in, lv = *p, d.level(d.userByID(currentUser(r).ID), p)
		}
	})
	if lv == lvlNone {
		writeErr(w, http.StatusNotFound, "unknown instance")
		return in, days, false
	}
	if lv < want {
		writeErr(w, http.StatusForbidden, "you may not do this for "+in.Name)
		return in, days, false
	}
	return in, days, true
}

// stepUpOK checks the caller's password and code again and answers 403
// when they are wrong.
func (m *Manager) stepUpOK(w http.ResponseWriter, r *http.Request, password, code string) bool {
	if err := m.stepUp(r, password, code); err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return false
	}
	return true
}

func validUsername(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 40 || strings.ContainsAny(s, "\r\n\t") {
		return "", errors.New("choose a username of 1 to 40 characters")
	}
	return s, nil
}

// ---- groups -------------------------------------------------------------

type groupView struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Access string `json:"access,omitempty"` // the caller's level on the whole group
}

func (m *Manager) apiListGroups(w http.ResponseWriter, r *http.Request) {
	out := []groupView{}
	m.store.View(func(d *Data) {
		u := d.userByID(currentUser(r).ID)
		for _, g := range d.Groups {
			lv := d.groupLevel(u, g.ID)
			visible := lv > lvlNone
			for _, in := range d.Instances {
				if !visible && in.Group == g.ID && d.level(u, in) > lvlNone {
					visible = true
				}
			}
			if visible {
				out = append(out, groupView{ID: g.ID, Name: g.Name, Access: levelName[lv]})
			}
		}
	})
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	writeJSON(w, http.StatusOK, out)
}

func groupName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 40 {
		return "", errors.New("give the group a name of 1 to 40 characters")
	}
	return s, nil
}

func (m *Manager) apiAddGroup(w http.ResponseWriter, r *http.Request) {
	var req struct{ Name string }
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	name, err := groupName(req.Name)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	g := &Group{ID: randomToken(9), Name: name, Created: time.Now().UTC()}
	err = m.store.Update(func(d *Data) error {
		for _, o := range d.Groups {
			if strings.EqualFold(o.Name, name) {
				return errors.New("a group with this name already exists")
			}
		}
		d.Groups = append(d.Groups, g)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	m.audit(r, "info", "", fmt.Sprintf("Group %q created", name))
	writeJSON(w, http.StatusOK, groupView{ID: g.ID, Name: g.Name})
}

func (m *Manager) apiRenameGroup(w http.ResponseWriter, r *http.Request) {
	var req struct{ Name string }
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	name, err := groupName(req.Name)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var old string
	err = m.store.Update(func(d *Data) error {
		g := d.group(r.PathValue("id"))
		if g == nil {
			return errors.New("unknown group")
		}
		for _, o := range d.Groups {
			if o != g && strings.EqualFold(o.Name, name) {
				return errors.New("another group already has that name")
			}
		}
		old, g.Name = g.Name, name
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if old != name {
		m.audit(r, "info", "", fmt.Sprintf("Group %q renamed to %q", old, name))
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) apiDeleteGroup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var name string
	err := m.store.Update(func(d *Data) error {
		g := d.group(id)
		if g == nil {
			return errors.New("unknown group")
		}
		name = g.Name
		for i, o := range d.Groups {
			if o == g {
				d.Groups = append(d.Groups[:i], d.Groups[i+1:]...)
				break
			}
		}
		for _, in := range d.Instances {
			if in.Group == id {
				in.Group = ""
			}
		}
		strip := func(gs []Grant) []Grant {
			out := gs[:0]
			for _, gr := range gs {
				if gr.Group != id {
					out = append(out, gr)
				}
			}
			return out
		}
		for _, u := range d.Users {
			u.Access = strip(u.Access)
		}
		for _, iv := range d.Invites {
			iv.Access = strip(iv.Access)
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	m.audit(r, "info", "", fmt.Sprintf("Group %q removed; its instances are no longer in a group", name))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---- users --------------------------------------------------------------

type userView struct {
	ID        string     `json:"id"`
	Username  string     `json:"username"`
	Role      string     `json:"role"`
	Access    []Grant    `json:"access"`
	TwoFactor bool       `json:"two_factor"`
	Passkeys  int        `json:"passkeys"`
	Created   time.Time  `json:"created"`
	LastLogin *time.Time `json:"last_login,omitempty"`
	You       bool       `json:"you"`
}

type inviteView struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"` // new, reset
	Username string    `json:"username,omitempty"`
	Role     string    `json:"role,omitempty"`
	Access   []Grant   `json:"access"`
	Created  time.Time `json:"created"`
	Expires  time.Time `json:"expires"`
	By       string    `json:"by"`
}

func (m *Manager) apiListUsers(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{}
	_ = m.store.Update(func(d *Data) error {
		d.pruneInvites(time.Now())
		users := make([]userView, 0, len(d.Users))
		for _, u := range d.Users {
			users = append(users, userView{ID: u.ID, Username: u.Username, Role: u.Role, Access: orEmpty(u.Access),
				TwoFactor: u.TOTPSecret != "", Passkeys: len(u.Passkeys), Created: u.Created, LastLogin: u.LastLogin,
				You: u.ID == currentUser(r).ID})
		}
		invites := make([]inviteView, 0, len(d.Invites))
		for _, iv := range d.Invites {
			v := inviteView{ID: iv.ID, Kind: "new", Role: iv.Role, Access: orEmpty(iv.Access), Created: iv.Created, Expires: iv.Expires, By: iv.By}
			if iv.UserID != "" {
				v.Kind = "reset"
				if u := d.userByID(iv.UserID); u != nil {
					v.Username = u.Username
				}
			}
			invites = append(invites, v)
		}
		out["users"], out["invites"] = users, invites
		return nil
	})
	writeJSON(w, http.StatusOK, out)
}

func orEmpty(g []Grant) []Grant {
	if g == nil {
		return []Grant{}
	}
	return g
}

type accessReq struct {
	Role     string  `json:"role"`
	Access   []Grant `json:"access"`
	Password string  `json:"password"`
	Code     string  `json:"code"`
}

func validRole(s string) bool { return s == "admin" || s == "user" }

// apiCreateInvite makes a one-time link for a new account. Inviting an
// admin asks for the password and a code again.
func (m *Manager) apiCreateInvite(w http.ResponseWriter, r *http.Request) {
	var req accessReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if !validRole(req.Role) {
		writeErr(w, http.StatusBadRequest, "choose admin or user")
		return
	}
	if req.Role == "admin" && !m.stepUpOK(w, r, req.Password, req.Code) {
		return
	}
	token := randomToken(24)
	iv := &Invite{ID: randomToken(9), TokenHash: hashToken(token), Role: req.Role, Created: time.Now().UTC(), By: currentUser(r).Name}
	iv.Expires = iv.Created.Add(inviteTTL)
	err := m.store.Update(func(d *Data) error {
		if req.Role == "user" {
			acc, err := d.cleanAccess(req.Access)
			if err != nil {
				return err
			}
			iv.Access = acc
		}
		d.pruneInvites(time.Now())
		if len(d.Invites) >= 50 {
			return errors.New("too many open invites; remove some first")
		}
		d.Invites = append(d.Invites, iv)
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	m.audit(r, "info", "", fmt.Sprintf("Invite link made for a new %s (valid 48 hours)", req.Role))
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "expires": iv.Expires})
}

func (m *Manager) apiDeleteInvite(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	found := false
	_ = m.store.Update(func(d *Data) error {
		for i, iv := range d.Invites {
			if iv.ID == id {
				d.Invites = append(d.Invites[:i], d.Invites[i+1:]...)
				found = true
				break
			}
		}
		return nil
	})
	if !found {
		writeErr(w, http.StatusNotFound, "unknown invite")
		return
	}
	m.audit(r, "info", "", "Invite link withdrawn")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) apiUpdateUser(w http.ResponseWriter, r *http.Request) {
	var req accessReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if !validRole(req.Role) {
		writeErr(w, http.StatusBadRequest, "choose admin or user")
		return
	}
	id := r.PathValue("id")
	var wasAdmin bool
	var name string
	m.store.View(func(d *Data) {
		if u := d.userByID(id); u != nil {
			wasAdmin, name = u.Role == "admin", u.Username
		}
	})
	if name == "" {
		writeErr(w, http.StatusNotFound, "unknown user")
		return
	}
	if req.Role == "admin" && !wasAdmin && !m.stepUpOK(w, r, req.Password, req.Code) {
		return
	}
	err := m.store.Update(func(d *Data) error {
		u := d.userByID(id)
		if u == nil {
			return errors.New("unknown user")
		}
		if u.Role == "admin" && req.Role != "admin" {
			if u.ID == currentUser(r).ID {
				return errors.New("you cannot take away your own admin role; ask another admin")
			}
			if d.admins() <= 1 {
				return errors.New("HassFleet needs at least one admin")
			}
		}
		acc, err := d.cleanAccess(req.Access)
		if err != nil {
			return err
		}
		if req.Role == "admin" {
			acc = nil
		}
		u.Role, u.Access = req.Role, acc
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	m.audit(r, "info", "", fmt.Sprintf("Rights of %q changed (%s)", name, req.Role))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) apiDeleteUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var name string
	err := m.store.Update(func(d *Data) error {
		u := d.userByID(id)
		if u == nil {
			return errors.New("unknown user")
		}
		if u.ID == currentUser(r).ID {
			return errors.New("you cannot remove your own account")
		}
		if u.Role == "admin" && d.admins() <= 1 {
			return errors.New("HassFleet needs at least one admin")
		}
		name = u.Username
		for i, o := range d.Users {
			if o == u {
				d.Users = append(d.Users[:i], d.Users[i+1:]...)
				break
			}
		}
		keep := d.Invites[:0]
		for _, iv := range d.Invites {
			if iv.UserID != id {
				keep = append(keep, iv)
			}
		}
		d.Invites = keep
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	m.dropUser(id, "")
	m.audit(r, "info", "", fmt.Sprintf("User %q removed", name))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// apiResetUser makes a one-time link with which a user who lost their
// password or phone sets a new password and authenticator. Asks for the
// admin's password and a code, since the link takes over the account.
func (m *Manager) apiResetUser(w http.ResponseWriter, r *http.Request) {
	var req struct{ Password, Code string }
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	id := r.PathValue("id")
	if id == currentUser(r).ID {
		writeErr(w, http.StatusBadRequest, "change your own password and authenticator under Settings")
		return
	}
	if !m.stepUpOK(w, r, req.Password, req.Code) {
		return
	}
	token := randomToken(24)
	var name string
	err := m.store.Update(func(d *Data) error {
		u := d.userByID(id)
		if u == nil {
			return errors.New("unknown user")
		}
		name = u.Username
		keep := d.Invites[:0]
		for _, iv := range d.Invites {
			if iv.UserID != id {
				keep = append(keep, iv)
			}
		}
		now := time.Now().UTC()
		d.Invites = append(keep, &Invite{ID: randomToken(9), TokenHash: hashToken(token), UserID: id, Created: now, Expires: now.Add(inviteTTL), By: currentUser(r).Name})
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	m.audit(r, "info", "", fmt.Sprintf("Sign-in reset link made for %q (valid 48 hours)", name))
	writeJSON(w, http.StatusOK, map[string]any{"token": token})
}

// ---- accepting an invite (not signed in) ---------------------------------

func (m *Manager) findInvite(d *Data, token string) *Invite {
	if token == "" {
		return nil
	}
	h := hashToken(token)
	now := time.Now()
	for _, iv := range d.Invites {
		if subtle.ConstantTimeCompare([]byte(iv.TokenHash), []byte(h)) == 1 && now.Before(iv.Expires) {
			return iv
		}
	}
	return nil
}

func (m *Manager) apiInviteCheck(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-HassFleet") != "1" {
		writeErr(w, http.StatusForbidden, "missing request header")
		return
	}
	var req struct{ Token string }
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ip := clientIP(r)
	if m.tooManyAttempts(ip, "") {
		writeErr(w, http.StatusTooManyRequests, "too many attempts; wait a few minutes")
		return
	}
	out := map[string]any{}
	m.store.View(func(d *Data) {
		if iv := m.findInvite(d, req.Token); iv != nil {
			out["kind"], out["role"], out["by"], out["expires"] = "new", iv.Role, iv.By, iv.Expires
			if u := d.userByID(iv.UserID); u != nil {
				out["kind"], out["username"] = "reset", u.Username
			}
		}
	})
	if out["kind"] == nil {
		m.sessions.fail(lockKeysIP(ip))
		writeErr(w, http.StatusNotFound, "this link was already used, was withdrawn or has expired; ask an admin for a new one")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (m *Manager) apiInviteAccept(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-HassFleet") != "1" {
		writeErr(w, http.StatusForbidden, "missing request header")
		return
	}
	var req struct{ Token, Username, Password string }
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ip := clientIP(r)
	if m.tooManyAttempts(ip, "") {
		writeErr(w, http.StatusTooManyRequests, "too many attempts; wait a few minutes")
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
	var by string
	reset := false
	err = m.store.Update(func(d *Data) error {
		iv := m.findInvite(d, req.Token)
		if iv == nil {
			return errInvalidInvite
		}
		by = iv.By
		if iv.UserID != "" {
			u = d.userByID(iv.UserID)
			if u == nil {
				return errInvalidInvite
			}
			reset = true
			u.PasswordHash, u.TOTPSecret, u.TOTPLastStep, u.RecoveryHashes, u.Passkeys = string(hash), "", 0, nil, nil
		} else {
			name, err := validUsername(req.Username)
			if err != nil {
				return err
			}
			if d.userByName(name) != nil {
				return errors.New("that username is taken; choose another")
			}
			u = newUser(name, string(hash), iv.Role)
			u.Access = iv.Access
			d.Users = append(d.Users, u)
		}
		for i, o := range d.Invites {
			if o == iv {
				d.Invites = append(d.Invites[:i], d.Invites[i+1:]...)
				break
			}
		}
		return nil
	})
	if errors.Is(err, errInvalidInvite) {
		m.sessions.fail(lockKeysIP(ip))
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	text := fmt.Sprintf("Account created with an invite from %s", by)
	if reset {
		m.dropUser(u.ID, "")
		text = fmt.Sprintf("New password set with a reset link from %s; two-factor and passkeys cleared", by)
	}
	setSessionCookie(w, r, m.sessions.create(u.ID, stateEnroll, ip))
	m.addEvent(Event{Level: "info", Text: text, User: u.Username, IP: ip})
	writeJSON(w, http.StatusOK, map[string]string{"next": "enroll"})
}

var errInvalidInvite = errors.New("this link was already used, was withdrawn or has expired; ask an admin for a new one")
