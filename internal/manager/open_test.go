package manager

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/BlameTheDNS/HassFleet/internal/connector"
	"github.com/BlameTheDNS/HassFleet/internal/enroll"
	"github.com/BlameTheDNS/HassFleet/internal/ha"
	"github.com/BlameTheDNS/HassFleet/internal/hatest"
)

// browser reaches every name at the test server and keeps cookies.
type browser struct {
	t    *testing.T
	c    *http.Client
	addr string
}

func newBrowser(t *testing.T, addr string) *browser {
	jar, _ := cookiejar.New(nil)
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	}}
	t.Cleanup(tr.CloseIdleConnections)
	return &browser{t: t, addr: addr, c: &http.Client{Transport: tr, Jar: jar}}
}

func (b *browser) do(method, u string, body io.Reader, headers ...string) (int, string, http.Header) {
	b.t.Helper()
	req, err := http.NewRequest(method, u, body)
	if err != nil {
		b.t.Fatal(err)
	}
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := b.c.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		b.t.Fatalf("%s %s: %v after %d bytes", method, u, err, len(raw))
	}
	return resp.StatusCode, string(raw), resp.Header
}

// enter does what the page behind an Open link does.
func (b *browser) enter(link string) (int, string) {
	b.t.Helper()
	page, ticket, _ := strings.Cut(link, "#")
	u, _ := url.Parse(page)
	code, body, _ := b.do("POST", page, strings.NewReader(`{"ticket":"`+ticket+`"}`), "Content-Type", "application/json", "Origin", u.Scheme+"://"+u.Host)
	return code, body
}

// socket connects to the fake Home Assistant's websocket and logs in there.
func (b *browser) socket(base string) (*websocket.Conn, error) { return b.socketFrom(base, base) }

func (b *browser) socketFrom(base, origin string) (*websocket.Conn, error) {
	u, _ := url.Parse(base)
	d := websocket.Dialer{Jar: b.c.Jar, HandshakeTimeout: 5 * time.Second, NetDial: func(string, string) (net.Conn, error) { return net.Dial("tcp", b.addr) }}
	c, _, err := d.Dial("ws://"+u.Host+"/api/websocket", http.Header{"Origin": {origin}})
	if err != nil {
		return nil, err
	}
	b.t.Cleanup(func() { c.Close() })
	var msg map[string]any
	_ = c.ReadJSON(&msg)
	_ = c.WriteJSON(map[string]string{"type": "auth", "access_token": hatest.Token})
	_ = c.ReadJSON(&msg)
	if msg["type"] != "auth_ok" {
		b.t.Fatalf("websocket: %v", msg)
	}
	return c, nil
}

// closes tells whether the other side ends the websocket within a few seconds.
func closes(c *websocket.Conn) bool {
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, _, err := c.ReadMessage()
	ne, ok := err.(net.Error)
	return err != nil && !(ok && ne.Timeout())
}

type openFleet struct {
	m    *Manager
	fake *hatest.Server
	api  apiClient
	addr string
	id   string
	base string
}

func newOpenFleet(t *testing.T, allow bool) openFleet {
	m := newTestManager(t)
	fake := hatest.New(t)
	// The same kind of limits as the real server has, but short.
	srv := httptest.NewUnstartedServer(m.Handler())
	srv.Config.ReadTimeout, srv.Config.WriteTimeout = 500*time.Millisecond, 500*time.Millisecond
	srv.Start()
	t.Cleanup(srv.Close)
	api := apiClient{t, srv.URL, signedIn(t, m)}
	id, keyText := addInstance(t, m, "Thuis & Zo")
	key, _ := enroll.Decode(keyText)
	runConnector(t, &connector.Connector{Key: key, Client: ha.New(fake.URL, hatest.Token), Mode: "docker", StatePath: filepath.Join(t.TempDir(), "s.json"), Version: "test", AllowOpening: allow})
	waitFor(t, "online", func() bool { v := m.testView(id); return v.Online && v.Status != nil })
	return openFleet{m, fake, api, strings.TrimPrefix(srv.URL, "http://"), id, "http://thuis-zo.ha.localhost"}
}

func (f openFleet) on(t *testing.T) {
	t.Helper()
	if code, out := f.api.send("PUT", "/api/settings/open", `{"domain":"*.ha.localhost"}`); code != 200 || out["domain"] != "ha.localhost" || out["test"] != "http://test.ha.localhost/.hassfleet/test" {
		t.Fatalf("domain: %d %v", code, out)
	}
	if code, out := f.api.send("PUT", "/api/instances/"+f.id+"/open", `{"on":true}`); code != 200 {
		t.Fatalf("on: %d %v", code, out)
	}
}

func (f openFleet) link(t *testing.T) string {
	t.Helper()
	code, out := f.api.send("POST", "/api/instances/"+f.id+"/open", "")
	if code != 200 {
		t.Fatalf("ticket: %d %v", code, out)
	}
	return out["url"].(string)
}

func TestOpenThroughHassFleet(t *testing.T) {
	f := newOpenFleet(t, true)
	if code, out := f.api.send("PUT", "/api/instances/"+f.id+"/open", `{"on":true}`); code != 400 {
		t.Fatalf("switched on without a domain: %d %v", code, out)
	}
	f.on(t)
	link := f.link(t)
	if !strings.HasPrefix(link, f.base+"/.hassfleet/enter#") {
		t.Fatal(link)
	}
	b := newBrowser(t, f.addr)
	if code, body, _ := b.do("GET", f.base+"/", nil, "Accept", "text/html"); code != 403 || !strings.Contains(body, "Open it from HassFleet") {
		t.Fatalf("without a session: %d %s", code, body)
	}
	if code, body, h := b.do("GET", strings.Split(link, "#")[0], nil); code != 200 || !strings.Contains(body, "location.hash") || !strings.Contains(h.Get("Content-Security-Policy"), "script-src 'nonce-") {
		t.Fatalf("enter page: %d %s", code, body)
	}
	if code, body := b.enter(link); code != 200 {
		t.Fatalf("enter: %d %s", code, body)
	}

	// The instance's own page, not the dashboard and not HassFleet's API.
	if code, body, h := b.do("GET", f.base+"/", nil); code != 200 || !strings.Contains(body, "Welcome home!") || h.Get("Content-Security-Policy") != "" {
		t.Fatalf("home: %d %v %s", code, h, body)
	}
	if code, _, _ := b.do("GET", f.base+"/api/state", nil); code != 404 {
		t.Fatalf("HassFleet's own API answers on an instance's address: %d", code)
	}

	// What Home Assistant gets: the request as it is, without HassFleet's
	// cookies, tokens or anything about where the browser is.
	u, _ := url.Parse(f.base)
	b.c.Jar.SetCookies(u, []*http.Cookie{{Name: "ingress", Value: "x"}, {Name: "hassfleet_session", Value: "secret"}})
	big := bytes.Repeat([]byte("x"), 3<<20)
	code, body, h := b.do("POST", f.base+"/echo?a=1;b=%2F&c", bytes.NewReader(big), "X-Forwarded-For", "192.168.1.2", "X-Forwarded-Proto", "http", "X-Real-Ip", "192.168.1.2", "Forwarded", "for=1.2.3.4", "X-Forwarded-Foo", "x", "X-Remote-User-Id", "1", "X-Supervisor-Token", "x")
	var got struct {
		Method, Host, Query string
		Headers             http.Header
		Size                int
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil || code != 200 {
		t.Fatalf("echo: %d %s", code, body)
	}
	if got.Method != "POST" || got.Query != "a=1;b=%2F&c" || got.Size != len(big) || got.Host != strings.TrimPrefix(f.fake.URL, "http://") {
		t.Errorf("arrived as %s %s ?%s %d bytes", got.Method, got.Host, got.Query, got.Size)
	}
	for k := range got.Headers {
		switch k {
		case "Accept-Encoding", "Content-Length", "User-Agent", "Cookie":
		default:
			t.Errorf("extra header %s: %v", k, got.Headers[k])
		}
	}
	if c := got.Headers.Get("Cookie"); c != "ingress=x" {
		t.Errorf("cookies %q", c)
	}
	if c := h.Values("Set-Cookie"); len(c) != 1 || c[0] != "ha=1; Path=/; HttpOnly" {
		t.Errorf("cookies set: %q", c)
	}

	// Longer than the dashboard's own limits, and no service worker.
	if code, body, _ := b.do("GET", f.base+"/slow", nil); code != 200 || body != "ab" {
		t.Fatalf("slow answer: %d %q", code, body)
	}
	if code, _, _ := b.do("GET", f.base+"/service_worker.js", nil, "Service-Worker", "script"); code != 404 {
		t.Fatalf("service worker: %d", code)
	}

	// A page of another instance is on the same site, so its requests carry
	// the cookie too. Only a link may lead here.
	other := "http://other.ha.localhost"
	for _, x := range []struct {
		method string
		want   int
		h      []string
	}{
		{"GET", 200, []string{"Sec-Fetch-Site", "same-origin", "Sec-Fetch-Mode", "cors", "Origin", f.base}},
		{"POST", 200, []string{"Sec-Fetch-Site", "same-origin", "Sec-Fetch-Mode", "navigate", "Origin", "null"}},
		{"POST", 200, []string{"Origin", f.base}},
		{"GET", 200, []string{"Sec-Fetch-Site", "cross-site", "Sec-Fetch-Mode", "navigate", "Sec-Fetch-Dest", "document"}},
		{"GET", 503, []string{"Sec-Fetch-Site", "same-site", "Sec-Fetch-Mode", "navigate", "Sec-Fetch-Dest", "iframe"}},
		{"GET", 503, []string{"Sec-Fetch-Site", "same-site", "Sec-Fetch-Mode", "no-cors", "Sec-Fetch-Dest", "image"}},
		{"POST", 503, []string{"Sec-Fetch-Site", "same-site", "Sec-Fetch-Mode", "navigate", "Sec-Fetch-Dest", "document", "Origin", other}},
		{"POST", 503, []string{"Origin", other}},
		{"POST", 503, []string{"Origin", "null"}},
	} {
		if code, _, _ := b.do(x.method, f.base+"/echo", nil, x.h...); code != x.want {
			t.Errorf("%s %v: %d, want %d", x.method, x.h, code, x.want)
		}
	}
	if _, err := b.socketFrom(f.base, other); err == nil {
		t.Error("a page of another instance can use the websocket")
	}

	ws, err := b.socket(f.base)
	if err != nil {
		t.Fatal(err)
	}
	v := f.m.testView(f.id).Open
	if v == nil || !v.Allowed || !v.On || v.Address != f.base || len(v.Now) != 1 || v.Now[0].Name != "admin" {
		t.Fatalf("view: %+v", v)
	}
	if !f.m.hasEvent("Thuis & Zo", "Home Assistant opened through HassFleet") || !f.m.hasEvent("Thuis & Zo", "Opening through HassFleet switched on") {
		t.Fatal("not in the activity")
	}
	// Opening again in the same browser is the same session.
	if code, _ := b.enter(f.link(t)); code != 200 || len(f.m.testView(f.id).Open.Now) != 1 {
		t.Fatalf("again: %d %+v", code, f.m.testView(f.id).Open.Now)
	}

	if code, out := f.api.send("DELETE", "/api/instances/"+f.id+"/open", ""); code != 200 || out["closed"] != 1.0 {
		t.Fatalf("close all: %d %v", code, out)
	}
	if !closes(ws) {
		t.Fatal("the websocket stays open after Close all")
	}
	// Not 401 or 403: Home Assistant's page would throw away its login.
	if code, _, _ := b.do("GET", f.base+"/echo", nil); code != 503 {
		t.Fatalf("after Close all: %d", code)
	}
}

func TestOpenTickets(t *testing.T) {
	f := newOpenFleet(t, true)
	f.on(t)
	link := f.link(t)
	page, ticket, _ := strings.Cut(link, "#")
	b := newBrowser(t, f.addr)
	body := `{"ticket":"` + ticket + `"}`
	for _, h := range [][]string{
		{"Content-Type", "application/json"},
		{"Content-Type", "application/json", "Origin", "http://evil.example"},
		{"Content-Type", "application/json", "Origin", "null"},
		{"Content-Type", "text/plain", "Origin", f.base},
	} {
		if code, _, _ := b.do("POST", page, strings.NewReader(body), h...); code != 403 {
			t.Fatalf("%v: %d", h, code)
		}
	}
	if code, _ := b.enter(link); code != 200 {
		t.Fatal("the ticket was used up by requests that were refused")
	}
	if code, _ := newBrowser(t, f.addr).enter(link); code != 403 {
		t.Fatalf("a ticket works twice: %d", code)
	}
	other := strings.Replace(f.link(t), "thuis-zo.", "other.", 1)
	if code, _ := newBrowser(t, f.addr).enter(other); code != 403 {
		t.Fatalf("a ticket works on another address: %d", code)
	}
	late := f.link(t)
	f.m.opener.mu.Lock()
	for k, x := range f.m.opener.tickets {
		x.expires = time.Now().Add(-time.Second)
		f.m.opener.tickets[k] = x
	}
	f.m.opener.mu.Unlock()
	if code, _ := newBrowser(t, f.addr).enter(late); code != 403 {
		t.Fatalf("an old ticket works: %d", code)
	}
	// On a real domain the cookie needs HTTPS, and is bound to the address.
	_ = f.m.store.Update(func(d *Data) error { d.OpenDomain = "ha.example.com"; return nil })
	link = f.link(t)
	if !strings.HasPrefix(link, "https://thuis-zo.ha.example.com/.hassfleet/enter#") {
		t.Fatal(link)
	}
	plain := strings.Replace(link, "https:", "http:", 1)
	if code, _ := b.enter(plain); code != 403 {
		t.Fatalf("works without HTTPS: %d", code)
	}
	page, ticket, _ = strings.Cut(plain, "#")
	code, _, h := b.do("POST", page, strings.NewReader(`{"ticket":"`+ticket+`"}`), "Content-Type", "application/json", "Origin", "https://thuis-zo.ha.example.com", "X-Forwarded-Proto", "https")
	if c := h.Get("Set-Cookie"); code != 200 || !strings.HasPrefix(c, "__Host-hassfleet-open=") || !strings.Contains(c, "; Secure") || !strings.Contains(c, "; HttpOnly") || strings.Contains(c, "Domain") {
		t.Fatalf("https: %d %q", code, c)
	}
	if code, body, _ := b.do("GET", "http://test.ha.example.com/.hassfleet/test", nil, "X-Forwarded-Proto", "https"); code != 200 || !strings.Contains(body, "It works") || !strings.Contains(body, "below ha.example.com") {
		t.Fatalf("test page: %d %s", code, body)
	}
	if code, body, _ := b.do("GET", "http://test.ha.example.com/.hassfleet/test", nil); code != 200 || !strings.Contains(body, "without HTTPS") {
		t.Fatalf("test page without HTTPS: %d %s", code, body)
	}
}

// What ends a session: rights, the switch, logging out, and time.
func TestOpenEnds(t *testing.T) {
	f := newOpenFleet(t, true)
	f.on(t)
	user := newUser("Sanne", "x", "user")
	user.Access = []Grant{{Instance: f.id, Level: "manage"}}
	_ = f.m.store.Update(func(d *Data) error { d.Users = append(d.Users, user); return nil })
	start := func() (*browser, *websocket.Conn, apiClient) {
		t.Helper()
		tok := f.m.sessions.create(user.ID, stateFull, "")
		api := apiClient{t, f.api.url, cookiePlain + "=" + tok}
		code, out := api.send("POST", "/api/instances/"+f.id+"/open", "")
		if code != 200 {
			t.Fatalf("ticket: %d %v", code, out)
		}
		b := newBrowser(t, f.addr)
		if code, body := b.enter(out["url"].(string)); code != 200 {
			t.Fatalf("enter: %d %s", code, body)
		}
		ws, err := b.socket(f.base)
		if err != nil {
			t.Fatal(err)
		}
		return b, ws, api
	}
	gone := func(what string, b *browser, ws *websocket.Conn) {
		t.Helper()
		if !closes(ws) {
			t.Fatalf("%s: the websocket stays open", what)
		}
		if code, _, _ := b.do("GET", f.base+"/echo", nil); code != 503 {
			t.Fatalf("%s: %d", what, code)
		}
	}

	b, ws, api := start()
	if code, _ := api.send("POST", "/api/logout", ""); code != 200 {
		t.Fatal("logout")
	}
	gone("logout", b, ws)

	b, ws, api = start()
	if code, _ := f.api.send("PATCH", "/api/users/"+user.ID, `{"role":"user","access":[{"instance":"`+f.id+`","level":"update"}]}`); code != 200 {
		t.Fatal("rights")
	}
	gone("fewer rights", b, ws)
	if code, _ := api.send("POST", "/api/instances/"+f.id+"/open", ""); code != 403 {
		t.Fatalf("a ticket without the right: %d", code)
	}
	if code, out := api.send("GET", "/api/instances/"+f.id, ""); code != 200 || out["open"] != nil {
		t.Fatalf("shown without the right: %d %v", code, out["open"])
	}
	_ = f.m.store.Update(func(d *Data) error {
		d.userByID(user.ID).Access = []Grant{{Instance: f.id, Level: "manage"}}
		return nil
	})

	b, ws, _ = start()
	if code, _ := f.api.send("PUT", "/api/instances/"+f.id+"/open", `{"on":false}`); code != 200 {
		t.Fatal("off")
	}
	gone("switched off", b, ws)
	f.on(t)

	// In use it stays; half an hour after the last request it ends.
	b, ws, _ = start()
	now := time.Now()
	f.m.sweepOpen(now.Add(2 * time.Hour))
	if code, _, _ := b.do("GET", f.base+"/echo", nil); code != 200 {
		t.Fatalf("ended while in use: %d", code)
	}
	f.m.sweepOpen(now.Add(12*time.Hour + time.Minute))
	gone("12 hours", b, ws)
	b, ws, _ = start()
	ws.Close()
	waitFor(t, "end by itself", func() bool {
		f.m.sweepOpen(time.Now().Add(31 * time.Minute))
		return len(f.m.testView(f.id).Open.Now) == 0
	})
	_ = b
}

func TestOpenNotAllowed(t *testing.T) {
	f := newOpenFleet(t, false)
	f.on(t)
	if v := f.m.testView(f.id).Open; v == nil || v.Allowed {
		t.Fatalf("view: %+v", v)
	}
	if code, out := f.api.send("POST", "/api/instances/"+f.id+"/open", ""); code != 409 || !strings.Contains(out["error"].(string), "does not allow") {
		t.Fatalf("ticket: %d %v", code, out)
	}
	// The connector refuses on its own, whatever the manager believes.
	_, err := f.m.dialInstance(context.Background(), "tcp", net.JoinHostPort(hex.EncodeToString([]byte(f.id)), "80"))
	if err == nil || !strings.Contains(err.Error(), "switched off in the HassFleet Connector") {
		t.Fatalf("connector: %v", err)
	}
}

// A Home Assistant that lets the connector's address in without a password is
// not opened.
func TestOpenTrustedNetworks(t *testing.T) {
	f := newOpenFleet(t, true)
	f.fake.SetTrusted(true)
	f.on(t)
	b := newBrowser(t, f.addr)
	if code, body := b.enter(f.link(t)); code != 200 {
		t.Fatalf("enter: %d %s", code, body)
	}
	code, body, _ := b.do("GET", f.base+"/", nil, "Accept", "text/html")
	if code != 502 || !strings.Contains(body, "trusted_networks") || strings.Contains(body, "Welcome home") {
		t.Fatalf("%d %s", code, body)
	}
	if _, err := b.socket(f.base); err == nil {
		t.Fatal("the websocket works")
	}
}

func TestOpenDomain(t *testing.T) {
	for in, want := range map[string]string{
		"ha.example.com": "ha.example.com", " https://*.HA.Example.com/ ": "ha.example.com", "ha.localhost:8080": "ha.localhost:8080", "": "",
		"example.com": "!", "fleet.example.com": "!", "localhost": "!", "192.168.1.5": "!", "ha example.com": "!", "ha..com": "!", "ha.example.com:99999": "!", "ha.example.com/path": "!",
	} {
		got, err := cleanDomain(in, "fleet.example.com:443")
		if (err != nil) != (want == "!") || err == nil && got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	d := &Data{Instances: []*Instance{{Name: "Oma's huis", OpenName: "omas-huis"}, {Name: "Omas huis"}, {Name: "Test"}, {Name: "日本"}, {Name: "Café Zoë"}}}
	for i, want := range []string{"omas-huis", "omas-huis-2", "test-2", "instance", "cafe-zoe"} {
		if got := openName(d, d.Instances[i]); got != want {
			t.Errorf("%s: %s, want %s", d.Instances[i].Name, got, want)
		}
	}
}
