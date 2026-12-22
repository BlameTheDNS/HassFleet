package manager

// Authentication: users, sessions, two-factor sign-in (TOTP with recovery
// codes), passkeys, the first-run setup code and the audit trail.
//
// Rules this file keeps (OWASP ASVS, NIST SP 800-63B):
//   - every account has a second factor; a password alone never gives access
//   - sessions end after 30 minutes idle or 12 hours, whichever comes first;
//     background refreshes do not count as activity
//   - the session token changes whenever the session gains rights
//   - changing a password, the authenticator, recovery codes or passkeys needs
//     the password and a current code again
//   - TOTP codes can be used once; recovery codes are stored hashed
//   - passkeys require user verification (PIN or biometrics) and are bound to
//     the HTTPS origin (or localhost) they were made on

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"golang.org/x/crypto/bcrypt"
	"rsc.io/qr"
)

const (
	cookiePlain  = "hassfleet_session"
	cookieSecure = "__Host-hassfleet"

	idleTimeout    = 30 * time.Minute
	absTimeout     = 12 * time.Hour
	pendingTimeout = 10 * time.Minute
	bcryptCost     = 12

	stateFull   = "full"   // signed in
	stateMFA    = "mfa"    // password checked, second factor missing
	stateEnroll = "enroll" // password checked, no second factor set up yet
)

// User is someone who can sign in to HassFleet.
type User struct {
	ID             string     `json:"id"`
	Username       string     `json:"username"`
	PasswordHash   string     `json:"password_hash"`
	Role           string     `json:"role"`
	TOTPSecret     string     `json:"totp_secret,omitempty"` // sealed
	TOTPLastStep   int64      `json:"totp_last_step,omitempty"`
	RecoveryHashes []string   `json:"recovery_hashes,omitempty"`
	Handle         string     `json:"handle"` // WebAuthn user handle, base64url
	Passkeys       []Passkey  `json:"passkeys,omitempty"`
	Created        time.Time  `json:"created"`
	Access         []Grant    `json:"access,omitempty"` // for role "user"
	LastLogin      *time.Time `json:"last_login,omitempty"`
}

// signedIn records a completed sign-in.
func (m *Manager) signedIn(userID string) {
	now := time.Now().UTC()
	_ = m.store.Update(func(d *Data) error {
		if u := d.userByID(userID); u != nil {
			u.LastLogin = &now
		}
		return nil
	})
}

// Passkey is a WebAuthn credential of a user.
type Passkey struct {
	ID         string              `json:"id"` // base64url credential ID
	Name       string              `json:"name"`
	RPID       string              `json:"rp_id"`
	Credential webauthn.Credential `json:"credential"`
	Created    time.Time           `json:"created"`
	LastUsed   *time.Time          `json:"last_used,omitempty"`
}

func newUser(username, hash, role string) *User {
	h := make([]byte, 32)
	_, _ = rand.Read(h)
	return &User{ID: randomToken(9), Username: username, PasswordHash: hash, Role: role,
		Handle: base64.RawURLEncoding.EncodeToString(h), Created: time.Now().UTC()}
}

func (d *Data) userByID(id string) *User {
	for _, u := range d.Users {
		if u.ID == id {
			return u
		}
	}
	return nil
}

func (d *Data) userByName(name string) *User {
	for _, u := range d.Users {
		if strings.EqualFold(u.Username, name) {
			return u
		}
	}
	return nil
}

// ---- sessions ---------------------------------------------------------------

type session struct {
	userID   string
	state    string
	ip       string
	created  time.Time
	seen     time.Time
	mfaFails int

	totpPending []byte                // secret being set up
	waPending   *webauthn.SessionData // passkey registration in progress
}

type passkeyLogin struct {
	data    *webauthn.SessionData
	rpid    string
	expires time.Time
}

type sessions struct {
	mu       sync.Mutex
	byToken  map[string]*session
	failures map[string][]time.Time
	pkLogins map[string]*passkeyLogin
}

func newSessions() *sessions {
	return &sessions{byToken: map[string]*session{}, failures: map[string][]time.Time{}, pkLogins: map[string]*passkeyLogin{}}
}

func (s *sessions) create(userID, state, ip string) string {
	t := randomToken(32)
	now := time.Now()
	s.mu.Lock()
	s.byToken[t] = &session{userID: userID, state: state, ip: ip, created: now, seen: now}
	s.mu.Unlock()
	return t
}

// get returns the live session for a token. touch marks user activity.
func (s *sessions) get(t string, touch bool) *session {
	s.mu.Lock()
	defer s.mu.Unlock()
	ss := s.byToken[t]
	if ss == nil {
		return nil
	}
	now := time.Now()
	limitIdle, limitAbs := idleTimeout, absTimeout
	if ss.state != stateFull {
		limitIdle, limitAbs = pendingTimeout, pendingTimeout
	}
	if now.Sub(ss.seen) > limitIdle || now.Sub(ss.created) > limitAbs {
		delete(s.byToken, t)
		return nil
	}
	if touch {
		ss.seen = now
	}
	return ss
}

// with runs fn on the session under the lock.
func (s *sessions) with(t string, fn func(ss *session)) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	ss := s.byToken[t]
	if ss == nil {
		return false
	}
	fn(ss)
	return true
}

// rotate replaces a token by a new one for an upgraded session.
func (s *sessions) rotate(old, state string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	ss := s.byToken[old]
	delete(s.byToken, old)
	if ss == nil {
		return ""
	}
	t := randomToken(32)
	now := time.Now()
	ns := &session{userID: ss.userID, state: state, ip: ss.ip, created: now, seen: now}
	s.byToken[t] = ns
	return t
}

func (s *sessions) drop(t string) { s.mu.Lock(); delete(s.byToken, t); s.mu.Unlock() }

// dropUser ends all sessions of a user except keep.
func (s *sessions) dropUser(userID, keep string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for t, ss := range s.byToken {
		if ss.userID == userID && t != keep {
			delete(s.byToken, t)
		}
	}
}

func (s *sessions) count(userID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, ss := range s.byToken {
		if ss.userID == userID && ss.state == stateFull {
			n++
		}
	}
	return n
}

// locked reports whether key had max failures within window.
func (s *sessions) locked(key string, max int, window time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	var keep []time.Time
	for _, t := range s.failures[key] {
		if time.Since(t) < window {
			keep = append(keep, t)
		}
	}
	if len(keep) == 0 {
		delete(s.failures, key)
	} else {
		s.failures[key] = keep
	}
	return len(keep) >= max
}

func (s *sessions) fail(keys ...string) {
	s.mu.Lock()
	for _, k := range keys {
		s.failures[k] = append(s.failures[k], time.Now())
	}
	s.mu.Unlock()
}

func (s *sessions) putPasskeyLogin(data *webauthn.SessionData, rpid string) string {
	t := randomToken(24)
	s.mu.Lock()
	for k, v := range s.pkLogins {
		if time.Now().After(v.expires) {
			delete(s.pkLogins, k)
		}
	}
	s.pkLogins[t] = &passkeyLogin{data: data, rpid: rpid, expires: time.Now().Add(5 * time.Minute)}
	s.mu.Unlock()
	return t
}

func (s *sessions) takePasskeyLogin(t string) *passkeyLogin {
	s.mu.Lock()
	defer s.mu.Unlock()
	pl := s.pkLogins[t]
	delete(s.pkLogins, t)
	if pl == nil || time.Now().After(pl.expires) {
		return nil
	}
	return pl
}

func lockKeysIP(ip string) string     { return "ip:" + ip }
func lockKeysUser(name string) string { return "user:" + strings.ToLower(name) }

// tooManyAttempts: 10 failures per IP or per username in 15 minutes.
func (m *Manager) tooManyAttempts(ip, username string) bool {
	if m.sessions.locked(lockKeysIP(ip), 10, 15*time.Minute) {
		return true
	}
	return username != "" && m.sessions.locked(lockKeysUser(username), 10, 15*time.Minute)
}

// ---- request helpers -----------------------------------------------------------

func secureRequest(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func sessionToken(r *http.Request) string {
	for _, name := range []string{cookieSecure, cookiePlain} {
		if c, err := r.Cookie(name); err == nil && c.Value != "" {
			return c.Value
		}
	}
	return ""
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	name := cookiePlain
	if secureRequest(r) {
		name = cookieSecure
	}
	http.SetCookie(w, &http.Cookie{Name: name, Value: token, Path: "/", HttpOnly: true,
		Secure: name == cookieSecure, SameSite: http.SameSiteStrictMode, MaxAge: int(absTimeout / time.Second)})
}

func clearSessionCookies(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: cookiePlain, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	if secureRequest(r) {
		http.SetCookie(w, &http.Cookie{Name: cookieSecure, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: true})
	}
}

type ctxKey int

const userKey ctxKey = 1

// reqUser is the signed-in user of a guarded request.
type reqUser struct {
	ID, Name, Role, Token string
}

func currentUser(r *http.Request) reqUser {
	u, _ := r.Context().Value(userKey).(reqUser)
	return u
}

// sessionFor returns the session and its token. Background refreshes send
// X-HassFleet-Poll and do not keep an idle session alive.
func (m *Manager) sessionFor(r *http.Request) (*session, string) {
	t := sessionToken(r)
	if t == "" {
		return nil, ""
	}
	ss := m.sessions.get(t, r.Header.Get("X-HassFleet-Poll") != "1")
	if ss == nil {
		return nil, ""
	}
	return ss, t
}

func (m *Manager) loggedIn(r *http.Request) bool {
	ss, _ := m.sessionFor(r)
	return ss != nil && ss.state == stateFull
}

// guard requires a full session, and for changes a custom header so another
// site cannot submit forms on the user's behalf.
func (m *Manager) guard(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Header.Get("X-HassFleet") != "1" {
			writeErr(w, http.StatusForbidden, "missing request header")
			return
		}
		ss, tok := m.sessionFor(r)
		if ss == nil || ss.state != stateFull {
			writeErr(w, http.StatusUnauthorized, "please log in")
			return
		}
		var ru reqUser
		m.store.View(func(d *Data) {
			if u := d.userByID(ss.userID); u != nil {
				ru = reqUser{ID: u.ID, Name: u.Username, Role: u.Role, Token: tok}
			}
		})
		if ru.ID == "" {
			m.sessions.drop(tok)
			writeErr(w, http.StatusUnauthorized, "please log in")
			return
		}
		h(w, r.WithContext(context.WithValue(r.Context(), userKey, ru)))
		if r.Method != http.MethodGet {
			// The change may mean that someone no longer may have an instance open.
			m.sweepOpen(time.Now())
		}
	}
}

// pending allows a request from a session in one of the given states.
func (m *Manager) pending(states ...string) func(r *http.Request) (*session, string, bool) {
	return func(r *http.Request) (*session, string, bool) {
		if r.Header.Get("X-HassFleet") != "1" {
			return nil, "", false
		}
		ss, tok := m.sessionFor(r)
		if ss == nil {
			return nil, "", false
		}
		for _, st := range states {
			if ss.state == st {
				return ss, tok, true
			}
		}
		return nil, "", false
	}
}

// audit records something a person did, with who and from where.
func (m *Manager) audit(r *http.Request, level, instance, text string) {
	u := currentUser(r)
	m.addEvent(Event{Level: level, Instance: instance, Text: text, User: u.Name, IP: clientIP(r), Kind: auditKind(text)})
}

// auditKind marks account and access changes as security notifications.
func auditKind(text string) string {
	for _, p := range []string{"Password changed", "Passkey ", "New recovery codes", "Invite link made", "Rights of ", "User ", "Sign-in reset link", "New connection key", "Notification settings", "Backup copies switched", "Opening through HassFleet", "Domain for opening", "Backup copy downloaded", "HassFleet's own backup"} {
		if strings.HasPrefix(text, p) {
			return kindSecurity
		}
	}
	return ""
}

// ---- first-run setup code ---------------------------------------------------------

// codeAlphabet leaves out characters that look alike (0/O, 1/I/L).
const codeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// randomCode returns groups of 4 characters, drawn without modulo bias.
func randomCode(groups int) string {
	var sb strings.Builder
	n, buf := 0, make([]byte, 1)
	for n < groups*4 {
		_, _ = rand.Read(buf)
		if int(buf[0]) >= 256-256%len(codeAlphabet) {
			continue
		}
		if n > 0 && n%4 == 0 {
			sb.WriteByte('-')
		}
		sb.WriteByte(codeAlphabet[int(buf[0])%len(codeAlphabet)])
		n++
	}
	return sb.String()
}

func normCode(s string) string {
	s = strings.ToUpper(s)
	return strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' {
			return -1
		}
		return r
	}, s)
}

// ---- TOTP (RFC 6238: SHA-1, 6 digits, 30 seconds) ----------------------------------

func totpAt(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	mac := hmac.New(sha1.New, secret)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := (binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff) % 1000000
	return fmt.Sprintf("%06d", v)
}

// totpCheck accepts the current code or one step either side, never a step
// at or before lastStep (a code works once). It returns the step used.
func totpCheck(secret []byte, code string, lastStep int64, now time.Time) (int64, bool) {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != 6 {
		return 0, false
	}
	cur := now.Unix() / 30
	for _, st := range []int64{cur - 1, cur, cur + 1} {
		if st <= lastStep {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(totpAt(secret, st)), []byte(code)) == 1 {
			return st, true
		}
	}
	return 0, false
}

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func totpURI(secret []byte, username string) string {
	label := url.PathEscape("HassFleet:" + username)
	q := url.Values{"secret": {b32.EncodeToString(secret)}, "issuer": {"HassFleet"}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {"30"}}
	return "otpauth://totp/" + label + "?" + q.Encode()
}

func qrDataURI(text string) string {
	c, err := qr.Encode(text, qr.M)
	if err != nil {
		return ""
	}
	c.Scale = 6
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(c.PNG())
}

// ---- recovery codes -------------------------------------------------------------

func newRecoveryCodes() (codes, hashes []string) {
	for i := 0; i < 10; i++ {
		c := strings.ToLower(randomCode(2)) // xxxx-xxxx, 40 bits
		codes = append(codes, c)
		hashes = append(hashes, hashRecovery(c))
	}
	return codes, hashes
}

func hashRecovery(c string) string {
	sum := sha256.Sum256([]byte("hassfleet-recovery:" + normCode(c)))
	return hex.EncodeToString(sum[:])
}

// useRecovery removes a matching code and reports whether one matched.
func useRecovery(u *User, code string) bool {
	h := hashRecovery(code)
	for i, rh := range u.RecoveryHashes {
		if subtle.ConstantTimeCompare([]byte(rh), []byte(h)) == 1 {
			u.RecoveryHashes = append(u.RecoveryHashes[:i:i], u.RecoveryHashes[i+1:]...)
			return true
		}
	}
	return false
}

// ---- second factor checks ---------------------------------------------------------

// checkSecondFactor verifies a TOTP or recovery code for user id and saves
// the change (used step or spent recovery code).
func (m *Manager) checkSecondFactor(userID, code string) (recovery bool, left int, ok bool) {
	_ = m.store.Update(func(d *Data) error {
		u := d.userByID(userID)
		if u == nil || u.TOTPSecret == "" {
			return errors.New("no user")
		}
		secret, err := m.store.open(u.TOTPSecret)
		if err != nil {
			return err
		}
		if st, good := totpCheck([]byte(secret), code, u.TOTPLastStep, time.Now()); good {
			u.TOTPLastStep, ok = st, true
			return nil
		}
		if strings.Contains(code, "-") || len(normCode(code)) == 8 {
			if useRecovery(u, code) {
				ok, recovery, left = true, true, len(u.RecoveryHashes)
				return nil
			}
		}
		return errors.New("wrong code")
	})
	return recovery, left, ok
}

// stepUp checks the password and a second-factor code again before a
// sensitive change. Answer a failure with 403: 401 tells the web page that
// the session ended.
func (m *Manager) stepUp(r *http.Request, password, code string) error {
	u := currentUser(r)
	ip := clientIP(r)
	if m.tooManyAttempts(ip, u.Name) {
		return errors.New("too many attempts; wait a few minutes")
	}
	var hash string
	m.store.View(func(d *Data) {
		if x := d.userByID(u.ID); x != nil {
			hash = x.PasswordHash
		}
	})
	if hash == "" || bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		m.sessions.fail(lockKeysIP(ip), lockKeysUser(u.Name))
		return errors.New("password or code is wrong")
	}
	if _, _, ok := m.checkSecondFactor(u.ID, code); !ok {
		m.sessions.fail(lockKeysIP(ip), lockKeysUser(u.Name))
		return errors.New("password or code is wrong")
	}
	return nil
}

// ---- passkeys -------------------------------------------------------------------

type waUser struct {
	u    *User
	rpid string
}

func (w waUser) WebAuthnID() []byte {
	b, _ := base64.RawURLEncoding.DecodeString(w.u.Handle)
	return b
}
func (w waUser) WebAuthnName() string        { return w.u.Username }
func (w waUser) WebAuthnDisplayName() string { return w.u.Username }
func (w waUser) WebAuthnCredentials() []webauthn.Credential {
	var out []webauthn.Credential
	for _, p := range w.u.Passkeys {
		if p.RPID == w.rpid {
			out = append(out, p.Credential)
		}
	}
	return out
}

// relyingParty returns a WebAuthn instance for the origin this request came
// from. Passkeys need HTTPS, or plain HTTP on localhost.
func relyingParty(r *http.Request) (*webauthn.WebAuthn, string, error) {
	host := r.Host
	hostname := host
	if h, _, err := net.SplitHostPort(host); err == nil {
		hostname = h
	}
	scheme := "http"
	if secureRequest(r) {
		scheme = "https"
	}
	if scheme == "http" && hostname != "localhost" {
		return nil, "", errors.New("passkeys need HTTPS: open HassFleet through its HTTPS address (for example via your reverse proxy)")
	}
	if net.ParseIP(strings.Trim(hostname, "[]")) != nil {
		return nil, "", errors.New("passkeys need a host name, not an IP address")
	}
	origin := scheme + "://" + host
	wa, err := webauthn.New(&webauthn.Config{RPDisplayName: "HassFleet", RPID: hostname, RPOrigins: []string{origin}})
	return wa, hostname, err
}

// ---- handlers: login ----------------------------------------------------------------

func (m *Manager) apiLogin(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-HassFleet") != "1" {
		writeErr(w, http.StatusForbidden, "missing request header")
		return
	}
	var req struct{ Username, Password string }
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ip := clientIP(r)
	if m.tooManyAttempts(ip, req.Username) {
		writeErr(w, http.StatusTooManyRequests, "too many attempts; wait a few minutes")
		return
	}
	var id, hash, name string
	var hasTOTP bool
	m.store.View(func(d *Data) {
		if u := d.userByName(strings.TrimSpace(req.Username)); u != nil {
			id, hash, name, hasTOTP = u.ID, u.PasswordHash, u.Username, u.TOTPSecret != ""
		}
	})
	if hash == "" {
		// Same work as a real check, so timing does not reveal usernames.
		_ = bcrypt.CompareHashAndPassword(m.dummyHash, []byte(req.Password))
	}
	if hash == "" || bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil {
		m.sessions.fail(lockKeysIP(ip), lockKeysUser(req.Username))
		m.addEvent(Event{Level: "warning", Text: fmt.Sprintf("Failed login for %q", trimTo(req.Username, 40)), IP: ip, Kind: kindSecurity})
		writeErr(w, http.StatusUnauthorized, "wrong username or password")
		return
	}
	state, next := stateMFA, "mfa"
	if !hasTOTP {
		state, next = stateEnroll, "enroll"
	}
	if old := sessionToken(r); old != "" {
		m.sessions.drop(old)
	}
	setSessionCookie(w, r, m.sessions.create(id, state, ip))
	if state == stateEnroll {
		m.addEvent(Event{Level: "info", Text: "Password accepted; two-factor setup required", User: name, IP: ip})
	}
	writeJSON(w, http.StatusOK, map[string]string{"next": next})
}

func (m *Manager) apiLoginMFA(w http.ResponseWriter, r *http.Request) {
	ss, tok, ok := m.pending(stateMFA)(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "your sign-in expired; start again")
		return
	}
	var req struct{ Code string }
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ip := clientIP(r)
	var name string
	m.store.View(func(d *Data) {
		if u := d.userByID(ss.userID); u != nil {
			name = u.Username
		}
	})
	if m.tooManyAttempts(ip, name) {
		writeErr(w, http.StatusTooManyRequests, "too many attempts; wait a few minutes")
		return
	}
	recovery, left, good := m.checkSecondFactor(ss.userID, req.Code)
	if !good {
		m.sessions.fail(lockKeysIP(ip), lockKeysUser(name))
		fails := 0
		m.sessions.with(tok, func(s *session) { s.mfaFails++; fails = s.mfaFails })
		if fails >= 5 {
			m.sessions.drop(tok)
			clearSessionCookies(w, r)
		}
		m.addEvent(Event{Level: "warning", Text: "Wrong two-factor code", User: name, IP: ip, Kind: kindSecurity})
		writeErr(w, http.StatusUnauthorized, "that code is not right")
		return
	}
	setSessionCookie(w, r, m.sessions.rotate(tok, stateFull))
	m.signedIn(ss.userID)
	text := "Logged in"
	if recovery {
		text = fmt.Sprintf("Logged in with a recovery code (%d left)", left)
	}
	m.addEvent(Event{Level: "info", Text: text, User: name, IP: ip})
	out := map[string]any{"ok": true}
	if recovery {
		out["recovery_left"] = left
	}
	writeJSON(w, http.StatusOK, out)
}

func (m *Manager) apiLogout(w http.ResponseWriter, r *http.Request) {
	if t := sessionToken(r); t != "" {
		if ss := m.sessions.get(t, false); ss != nil && ss.state == stateFull {
			var name string
			m.store.View(func(d *Data) {
				if u := d.userByID(ss.userID); u != nil {
					name = u.Username
				}
			})
			m.addEvent(Event{Level: "info", Text: "Logged out", User: name, IP: clientIP(r)})
		}
		m.sessions.drop(t)
		m.closeOpen(func(s *openSession) bool { return s.parent == t })
	}
	clearSessionCookies(w, r)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---- handlers: authenticator app ------------------------------------------------------

// apiTOTPBegin starts setting up an authenticator: during setup and first
// sign-in (enroll state) or, with step-up, to replace it.
func (m *Manager) apiTOTPBegin(w http.ResponseWriter, r *http.Request) {
	ss, tok, ok := m.pending(stateEnroll, stateFull)(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "please log in")
		return
	}
	if ss.state == stateFull {
		var req struct{ Password, Code string }
		if err := readJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		var ru reqUser
		m.store.View(func(d *Data) {
			if u := d.userByID(ss.userID); u != nil {
				ru = reqUser{ID: u.ID, Name: u.Username, Role: u.Role, Token: tok}
			}
		})
		if err := m.stepUp(r.WithContext(context.WithValue(r.Context(), userKey, ru)), req.Password, req.Code); err != nil {
			writeErr(w, http.StatusForbidden, err.Error())
			return
		}
	}
	secret := make([]byte, 20)
	_, _ = rand.Read(secret)
	m.sessions.with(tok, func(s *session) { s.totpPending = secret })
	var name string
	m.store.View(func(d *Data) {
		if u := d.userByID(ss.userID); u != nil {
			name = u.Username
		}
	})
	uri := totpURI(secret, name)
	writeJSON(w, http.StatusOK, map[string]string{"secret": b32.EncodeToString(secret), "uri": uri, "qr": qrDataURI(uri)})
}

// apiTOTPConfirm checks the first code from the new authenticator, saves it,
// and returns fresh recovery codes.
func (m *Manager) apiTOTPConfirm(w http.ResponseWriter, r *http.Request) {
	ss, tok, ok := m.pending(stateEnroll, stateFull)(r)
	if !ok || ss.totpPending == nil {
		writeErr(w, http.StatusUnauthorized, "start again")
		return
	}
	var req struct{ Code string }
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	st, good := totpCheck(ss.totpPending, req.Code, 0, time.Now())
	if !good {
		writeErr(w, http.StatusBadRequest, "that code is not right; check the time on your phone and try the next code")
		return
	}
	sealed := m.store.seal(string(ss.totpPending))
	codes, hashes := newRecoveryCodes()
	var name string
	_ = m.store.Update(func(d *Data) error {
		u := d.userByID(ss.userID)
		if u == nil {
			return errors.New("no user")
		}
		u.TOTPSecret, u.TOTPLastStep, u.RecoveryHashes, name = sealed, st, hashes, u.Username
		return nil
	})
	newTok := m.sessions.rotate(tok, stateFull)
	setSessionCookie(w, r, newTok)
	if ss.state == stateFull {
		m.dropUser(ss.userID, newTok)
		m.addEvent(Event{Level: "info", Text: "Authenticator app replaced", User: name, IP: clientIP(r), Kind: kindSecurity})
	} else {
		m.signedIn(ss.userID)
		m.addEvent(Event{Level: "info", Text: "Two-factor sign-in set up", User: name, IP: clientIP(r)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": codes})
}

func (m *Manager) apiRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	var req struct{ Password, Code string }
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := m.stepUp(r, req.Password, req.Code); err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	codes, hashes := newRecoveryCodes()
	u := currentUser(r)
	_ = m.store.Update(func(d *Data) error {
		if x := d.userByID(u.ID); x != nil {
			x.RecoveryHashes = hashes
		}
		return nil
	})
	m.audit(r, "info", "", "New recovery codes made (old ones no longer work)")
	writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": codes})
}

func (m *Manager) apiSecurity(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	out := map[string]any{"sessions": m.sessions.count(u.ID)}
	m.store.View(func(d *Data) {
		x := d.userByID(u.ID)
		if x == nil {
			return
		}
		out["username"] = x.Username
		out["totp"] = x.TOTPSecret != ""
		out["recovery_left"] = len(x.RecoveryHashes)
		pks := []map[string]any{}
		for _, p := range x.Passkeys {
			pks = append(pks, map[string]any{"id": p.ID, "name": p.Name, "rp_id": p.RPID, "created": p.Created, "last_used": p.LastUsed})
		}
		out["passkeys"] = pks
	})
	writeJSON(w, http.StatusOK, out)
}

func (m *Manager) apiLogoutOthers(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	m.dropUser(u.ID, u.Token)
	m.audit(r, "info", "", "Logged out other sessions")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) apiPassword(w http.ResponseWriter, r *http.Request) {
	var req struct{ Current, Code, New string }
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := validPassword(req.New); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := m.stepUp(r, req.Current, req.Code); err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	nh, err := bcrypt.GenerateFromPassword([]byte(req.New), bcryptCost)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	u := currentUser(r)
	_ = m.store.Update(func(d *Data) error {
		if x := d.userByID(u.ID); x != nil {
			x.PasswordHash = string(nh)
		}
		return nil
	})
	m.dropUser(u.ID, u.Token)
	m.audit(r, "info", "", "Password changed (other sessions logged out)")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func validPassword(p string) error {
	if len(p) < 10 {
		return errors.New("use a password of at least 10 characters")
	}
	if len(p) > 72 {
		return errors.New("use a password of at most 72 characters")
	}
	return nil
}

func trimTo(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// ---- handlers: passkeys ------------------------------------------------------------

func (m *Manager) apiPasskeyRegisterBegin(w http.ResponseWriter, r *http.Request) {
	var req struct{ Password, Code string }
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	wa, rpid, err := relyingParty(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := m.stepUp(r, req.Password, req.Code); err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	u := currentUser(r)
	var wu waUser
	m.store.View(func(d *Data) {
		if x := d.userByID(u.ID); x != nil {
			cp := *x
			wu = waUser{u: &cp, rpid: rpid}
		}
	})
	if wu.u == nil {
		writeErr(w, http.StatusUnauthorized, "please log in")
		return
	}
	var exclude []protocol.CredentialDescriptor
	for _, c := range wu.WebAuthnCredentials() {
		exclude = append(exclude, c.Descriptor())
	}
	opts, data, err := wa.BeginRegistration(wu,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationRequired,
		}),
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
		webauthn.WithExclusions(exclude),
	)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	m.sessions.with(u.Token, func(s *session) { s.waPending = data })
	writeJSON(w, http.StatusOK, opts)
}

func (m *Manager) apiPasskeyRegisterFinish(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var data *webauthn.SessionData
	m.sessions.with(u.Token, func(s *session) { data, s.waPending = s.waPending, nil })
	if data == nil {
		writeErr(w, http.StatusBadRequest, "start adding the passkey again")
		return
	}
	wa, rpid, err := relyingParty(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var wu waUser
	m.store.View(func(d *Data) {
		if x := d.userByID(u.ID); x != nil {
			cp := *x
			wu = waUser{u: &cp, rpid: rpid}
		}
	})
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	cred, err := wa.FinishRegistration(wu, *data, r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "the passkey could not be added: "+protocolMessage(err))
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		name = "Passkey"
	}
	name = trimTo(name, 60)
	_ = m.store.Update(func(d *Data) error {
		x := d.userByID(u.ID)
		if x == nil {
			return errors.New("no user")
		}
		x.Passkeys = append(x.Passkeys, Passkey{ID: base64.RawURLEncoding.EncodeToString(cred.ID), Name: name, RPID: rpid, Credential: *cred, Created: time.Now().UTC()})
		return nil
	})
	m.audit(r, "info", "", fmt.Sprintf("Passkey %q added for %s", name, rpid))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) apiPasskeyDelete(w http.ResponseWriter, r *http.Request) {
	var req struct{ Password, Code string }
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := m.stepUp(r, req.Password, req.Code); err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	u, id := currentUser(r), r.PathValue("id")
	var name string
	_ = m.store.Update(func(d *Data) error {
		x := d.userByID(u.ID)
		if x == nil {
			return errors.New("no user")
		}
		for i, p := range x.Passkeys {
			if p.ID == id {
				name = p.Name
				x.Passkeys = append(x.Passkeys[:i:i], x.Passkeys[i+1:]...)
				return nil
			}
		}
		return errors.New("not found")
	})
	if name == "" {
		writeErr(w, http.StatusNotFound, "unknown passkey")
		return
	}
	m.audit(r, "info", "", fmt.Sprintf("Passkey %q removed", name))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) apiPasskeyLoginBegin(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-HassFleet") != "1" {
		writeErr(w, http.StatusForbidden, "missing request header")
		return
	}
	if m.tooManyAttempts(clientIP(r), "") {
		writeErr(w, http.StatusTooManyRequests, "too many attempts; wait a few minutes")
		return
	}
	wa, rpid, err := relyingParty(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	opts, data, err := wa.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": m.sessions.putPasskeyLogin(data, rpid), "options": opts})
}

func (m *Manager) apiPasskeyLoginFinish(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-HassFleet") != "1" {
		writeErr(w, http.StatusForbidden, "missing request header")
		return
	}
	ip := clientIP(r)
	pl := m.sessions.takePasskeyLogin(r.URL.Query().Get("token"))
	if pl == nil {
		writeErr(w, http.StatusBadRequest, "the sign-in expired; try again")
		return
	}
	wa, rpid, err := relyingParty(r)
	if err != nil || rpid != pl.rpid {
		writeErr(w, http.StatusBadRequest, "passkeys are not available on this address")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var userID, name string
	handler := func(rawID, userHandle []byte) (webauthn.User, error) {
		var found waUser
		m.store.View(func(d *Data) {
			h := base64.RawURLEncoding.EncodeToString(userHandle)
			for _, u := range d.Users {
				if subtle.ConstantTimeCompare([]byte(u.Handle), []byte(h)) == 1 {
					cp := *u
					found = waUser{u: &cp, rpid: rpid}
				}
			}
		})
		if found.u == nil {
			return nil, errors.New("unknown passkey")
		}
		userID, name = found.u.ID, found.u.Username
		return found, nil
	}
	cred, err := wa.FinishDiscoverableLogin(handler, *pl.data, r)
	if err != nil || cred == nil {
		m.sessions.fail(lockKeysIP(ip))
		m.addEvent(Event{Level: "warning", Text: "Failed passkey sign-in", IP: ip, Kind: kindSecurity})
		writeErr(w, http.StatusUnauthorized, "the passkey was not accepted")
		return
	}
	if cred.Authenticator.CloneWarning {
		m.addEvent(Event{Level: "error", Text: "Passkey refused: its counter went backwards (possible copy)", User: name, IP: ip, Kind: kindSecurity})
		writeErr(w, http.StatusUnauthorized, "the passkey was not accepted")
		return
	}
	now := time.Now().UTC()
	id := base64.RawURLEncoding.EncodeToString(cred.ID)
	_ = m.store.Update(func(d *Data) error {
		if u := d.userByID(userID); u != nil {
			for i := range u.Passkeys {
				if u.Passkeys[i].ID == id {
					u.Passkeys[i].Credential.Authenticator = cred.Authenticator
					u.Passkeys[i].LastUsed = &now
				}
			}
		}
		return nil
	})
	if old := sessionToken(r); old != "" {
		m.sessions.drop(old)
	}
	setSessionCookie(w, r, m.sessions.create(userID, stateFull, ip))
	m.signedIn(userID)
	m.addEvent(Event{Level: "info", Text: "Logged in with a passkey", User: name, IP: ip})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func protocolMessage(err error) string {
	var pe *protocol.Error
	if errors.As(err, &pe) && pe.Details != "" {
		return pe.Details
	}
	return err.Error()
}
