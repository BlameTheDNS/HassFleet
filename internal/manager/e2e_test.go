package manager

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/BlameTheDNS/HassFleet/internal/connector"
	"github.com/BlameTheDNS/HassFleet/internal/enroll"
	"github.com/BlameTheDNS/HassFleet/internal/ha"
	"github.com/BlameTheDNS/HassFleet/internal/hatest"
	"github.com/BlameTheDNS/HassFleet/internal/proto"
)

func newTestManager(t *testing.T) *Manager {
	t.Helper()
	m, err := New(Config{DataDir: t.TempDir(), Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{m.cert}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go m.serveControlOn(ln)
	_ = m.store.Update(func(d *Data) error { d.PublicAddress = ln.Addr().String(); return nil })
	return m
}

func addInstance(t *testing.T, m *Manager, name string) (string, string) {
	t.Helper()
	in := &Instance{ID: randomToken(9), Name: name, Mode: "app", Created: time.Now()}
	var key string
	err := m.store.Update(func(d *Data) error {
		var err error
		key, err = m.newCode(d, in)
		d.Instances = append(d.Instances, in)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return in.ID, key
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func (m *Manager) testView(id string) instanceView {
	in, days, _ := m.findInstance(id)
	return m.view(in, days, lvlManage)
}

func TestConnectorEndToEnd(t *testing.T) {
	m := newTestManager(t)
	fake := hatest.New(t)
	id, keyText := addInstance(t, m, "Thuis")
	key, err := enroll.Decode(keyText)
	if err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(t.TempDir(), "state.json")
	ctx, cancel := context.WithCancel(context.Background())
	c := &connector.Connector{Key: key, Client: ha.New(fake.URL, hatest.Token), Mode: "app", StatePath: statePath, Version: "test"}
	done := make(chan error, 1)
	go func() { done <- c.Run(ctx) }()

	waitFor(t, "online with status", func() bool {
		v := m.testView(id)
		return v.Online && v.Status != nil
	})
	v := m.testView(id)
	if !v.Enrolled || len(v.Status.Updates) != 4 || len(v.Status.Issues) != 1 {
		t.Fatalf("unexpected view: %+v", v)
	}

	// The connector refuses anything outside its allowlist.
	if _, err := m.call(id, proto.Request{Op: "call_service"}, 5*time.Second); err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("expected refusal, got %v", err)
	}

	if err := m.install(id, []string{"update.home_assistant_core_update"}, true); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "install call", func() bool { return len(fake.Installed()) == 1 })
	if got := fake.Installed()[0]; got["entity_id"] != "update.home_assistant_core_update" || got["backup"] != true {
		t.Fatalf("install body = %v", got)
	}

	// Reconnect: the stored token is used, not the (now spent) code.
	cancel()
	<-done
	waitFor(t, "offline", func() bool { return !m.testView(id).Online })
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	go func() { _ = c.Run(ctx2) }()
	waitFor(t, "online again", func() bool { return m.testView(id).Online })

	// A second connector with the same key but no stored token is refused.
	other := &connector.Connector{Key: key, Client: ha.New(fake.URL, hatest.Token), Mode: "app", StatePath: filepath.Join(t.TempDir(), "s.json"), Version: "test"}
	ctx3, cancel3 := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel3()
	if err := other.RunOnce(ctx3); !errors.Is(err, connector.ErrKeyRejected) {
		t.Fatalf("reused key: got %v, want ErrKeyRejected", err)
	}
}

func TestWrongFingerprintRefused(t *testing.T) {
	m := newTestManager(t)
	fake := hatest.New(t)
	_, keyText := addInstance(t, m, "Thuis")
	key, _ := enroll.Decode(keyText)
	key.Fingerprint = strings.Repeat("0", 64)
	c := &connector.Connector{Key: key, Client: ha.New(fake.URL, hatest.Token), Mode: "app", StatePath: filepath.Join(t.TempDir(), "s.json")}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.RunOnce(ctx); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("expected certificate mismatch, got %v", err)
	}
}

func TestAPISetupAndAuth(t *testing.T) {
	m := newTestManager(t)
	srv := httptest.NewServer(m.Handler())
	defer srv.Close()

	do := func(method, path, body, cookie string, header bool) (*http.Response, map[string]any) {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if header {
			req.Header.Set("X-HassFleet", "1")
		}
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp, out
	}
	cookieOf := func(r *http.Response) string {
		for _, c := range r.Cookies() {
			if c.MaxAge >= 0 && c.Value != "" {
				return c.Name + "=" + c.Value
			}
		}
		t.Fatal("no session cookie")
		return ""
	}
	admin := func(code, user, pw string) string {
		return `{"setup_code":"` + code + `","username":"` + user + `","password":"` + pw + `"}`
	}

	// First account: needs the request header and the setup code from the log.
	if r, _ := do("POST", "/api/setup/admin", admin(m.setupCode, "admin", "long-enough-pw"), "", false); r.StatusCode != 403 {
		t.Fatalf("missing header: %d", r.StatusCode)
	}
	if r, _ := do("POST", "/api/setup/admin", admin("WRONG-CODE-1234", "admin", "long-enough-pw"), "", true); r.StatusCode != 401 {
		t.Fatalf("wrong setup code: %d", r.StatusCode)
	}
	if r, _ := do("POST", "/api/setup/admin", admin(m.setupCode, "admin", "short"), "", true); r.StatusCode != 400 {
		t.Fatalf("short password: %d", r.StatusCode)
	}
	r, _ := do("POST", "/api/setup/admin", admin(strings.ToLower(m.setupCode), "admin", "long-enough-pw"), "", true)
	if r.StatusCode != 200 {
		t.Fatalf("create admin: %d", r.StatusCode)
	}
	cookie := cookieOf(r)
	if r, _ := do("POST", "/api/setup/admin", admin("x", "x", "long-enough-pw"), "", true); r.StatusCode != 401 {
		t.Fatalf("second admin after setup code is spent: %d", r.StatusCode)
	}

	// Without two-factor set up, nothing else is allowed.
	if r, _ := do("GET", "/api/instances", "", cookie, false); r.StatusCode != 401 {
		t.Fatalf("instances before 2FA: %d", r.StatusCode)
	}
	r, out := do("POST", "/api/2fa/begin", `{}`, cookie, true)
	if r.StatusCode != 200 || out["secret"] == nil || !strings.HasPrefix(out["qr"].(string), "data:image/png;base64,") {
		t.Fatalf("2fa begin: %d %v", r.StatusCode, out)
	}
	secret, err := b32.DecodeString(out["secret"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := do("POST", "/api/2fa/confirm", `{"code":"000000"}`, cookie, true); r.StatusCode != 400 && totpAt(secret, time.Now().Unix()/30) != "000000" {
		t.Fatalf("wrong first code: %d", r.StatusCode)
	}
	setupCode := totpAt(secret, time.Now().Unix()/30)
	r, out = do("POST", "/api/2fa/confirm", `{"code":"`+setupCode+`"}`, cookie, true)
	if r.StatusCode != 200 {
		t.Fatalf("2fa confirm: %d %v", r.StatusCode, out)
	}
	codes := out["recovery_codes"].([]any)
	if len(codes) != 10 {
		t.Fatalf("recovery codes: %v", codes)
	}
	if rr, _ := do("GET", "/api/instances", "", cookie, false); rr.StatusCode != 401 {
		t.Fatalf("old token still valid after upgrade: %d", rr.StatusCode)
	}
	cookie = cookieOf(r)
	if r, _ := do("GET", "/api/instances", "", "", false); r.StatusCode != 401 {
		t.Fatalf("no cookie: %d", r.StatusCode)
	}
	r, out = do("POST", "/api/instances", `{"name":"Ouders","mode":"app"}`, cookie, true)
	if r.StatusCode != 200 || !strings.HasPrefix(out["connection_key"].(string), "hfk1_") {
		t.Fatalf("add instance: %d %v", r.StatusCode, out)
	}
	if r, _ := do("POST", "/api/instances", `{"name":"ouders","mode":"app"}`, cookie, true); r.StatusCode != 400 {
		t.Fatalf("duplicate name: %d", r.StatusCode)
	}

	// Signing in again: the password alone is not enough.
	if r, _ := do("POST", "/api/login", `{"username":"admin","password":"wrong-password"}`, "", true); r.StatusCode != 401 {
		t.Fatalf("wrong password: %d", r.StatusCode)
	}
	r, out = do("POST", "/api/login", `{"username":"admin","password":"long-enough-pw"}`, "", true)
	if r.StatusCode != 200 || out["next"] != "mfa" {
		t.Fatalf("login: %d %v", r.StatusCode, out)
	}
	pending := cookieOf(r)
	if r, _ := do("GET", "/api/instances", "", pending, false); r.StatusCode != 401 {
		t.Fatalf("instances with password only: %d", r.StatusCode)
	}
	// The code used for setup cannot be used again.
	if r, _ := do("POST", "/api/login/mfa", `{"code":"`+setupCode+`"}`, pending, true); r.StatusCode != 401 {
		t.Fatalf("replayed code accepted: %d", r.StatusCode)
	}
	// A recovery code works once.
	rc := codes[0].(string)
	r, out = do("POST", "/api/login/mfa", `{"code":"`+rc+`"}`, pending, true)
	if r.StatusCode != 200 || out["recovery_left"].(float64) != 9 {
		t.Fatalf("recovery login: %d %v", r.StatusCode, out)
	}
	full := cookieOf(r)
	r, _ = do("POST", "/api/login", `{"username":"admin","password":"long-enough-pw"}`, "", true)
	if r2, _ := do("POST", "/api/login/mfa", `{"code":"`+rc+`"}`, cookieOf(r), true); r2.StatusCode != 401 {
		t.Fatalf("recovery code reused: %d", r2.StatusCode)
	}

	// Changing the password needs a second-factor code too.
	if r, _ := do("POST", "/api/password", `{"current":"long-enough-pw","code":"","new":"another-long-pw"}`, full, true); r.StatusCode != 401 {
		t.Fatalf("password change without code: %d", r.StatusCode)
	}
	if r, _ := do("POST", "/api/password", `{"current":"long-enough-pw","code":"`+codes[1].(string)+`","new":"another-long-pw"}`, full, true); r.StatusCode != 200 {
		t.Fatalf("password change: %d", r.StatusCode)
	}
	// Who did what is recorded.
	r, _ = do("GET", "/api/events", "", full, false)
	var evs []Event
	m.mu.Lock()
	evs = append(evs, m.events...)
	m.mu.Unlock()
	found := false
	for _, e := range evs {
		if e.Instance == "Ouders" && e.User == "admin" && e.IP != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("instance added without user/IP in the audit trail: %+v", evs)
	}
}

func TestTOTP(t *testing.T) {
	// RFC 6238 test vector (SHA-1, T = 59 s): 94287082, last 6 digits.
	secret := []byte("12345678901234567890")
	if got := totpAt(secret, 59/30); got != "287082" {
		t.Fatalf("totp = %s, want 287082", got)
	}
	now := time.Unix(59, 0)
	if st, ok := totpCheck(secret, "287082", 0, now); !ok || st != 1 {
		t.Fatal("valid code refused")
	}
	if _, ok := totpCheck(secret, "287082", 1, now); ok {
		t.Fatal("code accepted twice")
	}
	if _, ok := totpCheck(secret, "123456", 0, now); ok {
		t.Fatal("wrong code accepted")
	}
}

// signedIn returns a session cookie for a fully signed-in admin.
func signedIn(t *testing.T, m *Manager) string {
	t.Helper()
	u := newUser("admin", "x", "admin")
	_ = m.store.Update(func(d *Data) error { d.Users = append(d.Users, u); return nil })
	return cookiePlain + "=" + m.sessions.create(u.ID, stateFull, "127.0.0.1")
}

func TestDirectInstance(t *testing.T) {
	m := newTestManager(t)
	fake := hatest.New(t)
	srv := httptest.NewServer(m.Handler())
	defer srv.Close()
	cookie := signedIn(t, m)

	body := `{"name":"Kantoor","mode":"direct","url":"` + fake.URL + `","token":"` + hatest.Token + `"}`
	req, _ := http.NewRequest("POST", srv.URL+"/api/instances", strings.NewReader(body))
	req.Header.Set("X-HassFleet", "1")
	req.Header.Set("Cookie", cookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("add direct: %d %v", resp.StatusCode, out)
	}
	id := out["id"].(string)
	waitFor(t, "direct status", func() bool { v := m.testView(id); return v.Online && v.Status != nil })

	// The token is stored encrypted, not in plain text.
	m.store.View(func(d *Data) {
		if strings.Contains(d.instance(id).EncToken, hatest.Token) {
			t.Fatal("token stored in plain text")
		}
	})
	if st := m.testView(id).Status; st.NotAdmin || st.User != "Owner" {
		t.Fatalf("user = %q, not admin = %v", st.User, st.NotAdmin)
	}

	send := func(method, path, body string) (int, map[string]any) {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		req.Header.Set("X-HassFleet", "1")
		req.Header.Set("Cookie", cookie)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	// A token of a user who is not an administrator is refused, when adding
	// and when replacing.
	if code, out := send("POST", "/api/instances", `{"name":"Zolder","mode":"direct","url":"`+fake.URL+`","token":"`+hatest.UserToken+`"}`); code != 400 || !strings.Contains(fmt.Sprint(out["error"]), "not an administrator") {
		t.Fatalf("non-admin token accepted when adding: %d %v", code, out)
	}
	if code, _ := send("PUT", "/api/instances/"+id+"/token", `{"token":"`+hatest.UserToken+`"}`); code != 400 {
		t.Fatalf("non-admin token accepted when replacing: %d", code)
	}
	if code, _ := send("PUT", "/api/instances/"+id+"/token", `{"token":"wrong"}`); code != 400 {
		t.Fatalf("a token that does not work was accepted: %d", code)
	}
	if code, out := send("PUT", "/api/instances/"+id+"/token", `{"token":"`+hatest.Token+`"}`); code != 200 {
		t.Fatalf("replace token: %d %v", code, out)
	}

	// An instance that still uses a non-admin token says so in its status.
	_ = m.store.Update(func(d *Data) error { d.instance(id).EncToken = m.store.seal(hatest.UserToken); return nil })
	m.refresh(id)
	if st := m.testView(id).Status; !st.NotAdmin || st.User != "HassFleet" {
		t.Fatalf("user = %q, not admin = %v; want HassFleet, true", st.User, st.NotAdmin)
	}
}
