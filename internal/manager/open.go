package manager

// Opening an instance's Home Assistant through HassFleet, for instances with
// a connector. Every instance gets its own host name below a domain that an
// admin sets (julian.ha.example.com), because Home Assistant keeps its login
// in the browser per address, and so that a page of an instance never shares
// an address with the dashboard.
//
// Someone who may manage the instance gets a ticket from the dashboard, which
// works once and for a minute. On the instance's own address it is exchanged
// for a cookie that is only sent there. The requests then go over the
// connector's link. Home Assistant still asks for its own login.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/yamux"

	"github.com/BlameTheDNS/HassFleet/internal/proto"
)

const (
	openCookiePlain  = "hassfleet_open"
	openCookieSecure = "__Host-hassfleet-open"
	ownCookies       = "hassfleet_"       // the start of all names HassFleet uses over HTTP
	ownCookiesSecure = "__Host-hassfleet" // and over HTTPS

	openPath     = "/.hassfleet/"
	openTestName = "test" // <this>.<domain> is for trying the domain

	ticketLife = time.Minute
	// maxOpenConns is per instance; a page with a camera or two needs several.
	maxOpenConns = 100
)

type openTicket struct {
	inst, user, name, parent string
	expires                  time.Time
}

// openSession is one browser that has an instance open.
type openSession struct {
	inst, user, name string
	parent           string // the dashboard session it came from
	started, seen    time.Time
	busy             int // requests that are running, such as Home Assistant's websocket
	ctx              context.Context
	end              context.CancelFunc
}

type opener struct {
	mu      sync.Mutex
	tickets map[string]openTicket
	byKey   map[string]*openSession // by the hash of the cookie
	proxy   *httputil.ReverseProxy
}

func (m *Manager) newOpener() *opener {
	o := &opener{tickets: map[string]openTicket{}, byKey: map[string]*openSession{}}
	o.proxy = &httputil.ReverseProxy{
		ErrorLog: log.New(io.Discard, "", 0),
		Transport: &http.Transport{
			DialContext:         m.dialInstance,
			DisableCompression:  true,
			MaxConnsPerHost:     maxOpenConns,
			MaxIdleConnsPerHost: 16,
			IdleConnTimeout:     time.Minute,
		},
		Rewrite: func(pr *httputil.ProxyRequest) {
			id, _ := pr.In.Context().Value(openKey).(string)
			// The transport keeps connections per host; the ID in hex is one.
			pr.Out.URL.Scheme, pr.Out.URL.Host = "http", hex.EncodeToString([]byte(id))
			pr.Out.URL.RawQuery = pr.In.URL.RawQuery
			pr.Out.Host = pr.In.Host
			dropOwnCookies(pr.Out.Header)
		},
		ModifyResponse: func(resp *http.Response) error {
			if why := resp.Header.Get(proto.OpenErrorHeader); why != "" {
				return openError(trimTo(why, 400))
			}
			cleanSetCookie(resp.Header)
			resp.Header.Del("Alt-Svc")
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			var why openError
			if !errors.As(err, &why) {
				why = "the connection to the instance was lost"
			}
			openRefuse(w, r, http.StatusBadGateway, "Home Assistant cannot be opened", sentence(string(why)))
		},
	}
	return o
}

const openKey ctxKey = 2

// openError is a reason to show to the person.
type openError string

func (e openError) Error() string { return string(e) }

func sentence(s string) string {
	if s == "" {
		return s
	}
	s = strings.ToUpper(s[:1]) + s[1:]
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

// dialInstance opens a stream to the instance's connector for HTTP.
func (m *Manager) dialInstance(ctx context.Context, _, addr string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	id, err := hex.DecodeString(host)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	var sess *yamux.Session
	if l := m.live[string(id)]; l != nil {
		sess = l.sess
	}
	m.mu.Unlock()
	if sess == nil {
		return nil, openError("the instance is offline")
	}
	stream, err := sess.Open()
	if err != nil {
		return nil, err
	}
	_ = stream.SetDeadline(time.Now().Add(20 * time.Second))
	var resp proto.Response
	if err = proto.Write(stream, proto.Request{Op: proto.OpOpen}); err == nil {
		err = proto.Read(stream, &resp)
	}
	if err == nil && !resp.OK {
		err = openError(resp.Error)
	}
	if err != nil {
		stream.Close()
		return nil, err
	}
	_ = stream.SetDeadline(time.Time{})
	return stream, nil
}

// ---- cookies --------------------------------------------------------------------

func ownCookie(name string) bool {
	return strings.HasPrefix(name, ownCookies) || strings.HasPrefix(name, ownCookiesSecure)
}

// dropOwnCookies takes HassFleet's cookies out of a request, so an instance
// never sees them.
func dropOwnCookies(h http.Header) {
	var keep []string
	for _, line := range h.Values("Cookie") {
		for _, c := range strings.Split(line, ";") {
			c = strings.TrimSpace(c)
			name, _, _ := strings.Cut(c, "=")
			if c != "" && !ownCookie(strings.TrimSpace(name)) {
				keep = append(keep, c)
			}
		}
	}
	h.Del("Cookie")
	if len(keep) > 0 {
		h.Set("Cookie", strings.Join(keep, "; "))
	}
}

// cleanSetCookie keeps an instance's cookies on its own address: without
// Domain, and without names HassFleet uses.
func cleanSetCookie(h http.Header) {
	list := h.Values("Set-Cookie")
	h.Del("Set-Cookie")
	for _, line := range list {
		parts := strings.Split(line, ";")
		name, _, _ := strings.Cut(parts[0], "=")
		if ownCookie(strings.TrimSpace(name)) {
			continue
		}
		keep := parts[:1]
		for _, p := range parts[1:] {
			if k, _, _ := strings.Cut(strings.TrimSpace(p), "="); !strings.EqualFold(strings.TrimSpace(k), "domain") {
				keep = append(keep, p)
			}
		}
		h.Add("Set-Cookie", strings.Join(keep, ";"))
	}
}

func hashKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// ---- host names -----------------------------------------------------------------

var (
	labelPattern  = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	notInLabel    = regexp.MustCompile(`[^a-z0-9]+`)
	labelReplacer = strings.NewReplacer("ä", "a", "á", "a", "à", "a", "â", "a", "å", "a", "ã", "a", "ë", "e", "é", "e", "è", "e", "ê", "e",
		"ï", "i", "í", "i", "î", "i", "ö", "o", "ó", "o", "ô", "o", "ø", "o", "ü", "u", "ú", "u", "û", "u", "ñ", "n", "ç", "c", "ß", "ss", "'", "", "’", "")
)

func hostOnly(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.TrimSuffix(strings.ToLower(host), ".")
}

func isLocalName(host string) bool {
	return host == "localhost" || strings.HasSuffix(host, ".localhost")
}

// cleanDomain checks the domain below which instances get their name. The
// dashboard itself, at dashboard, may not be in it.
func cleanDomain(s, dashboard string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if _, rest, ok := strings.Cut(s, "://"); ok {
		s = rest
	}
	s = strings.TrimSuffix(strings.TrimPrefix(s, "*."), "/")
	if s == "" {
		return "", nil
	}
	host, port, err := net.SplitHostPort(s)
	if err != nil {
		host, port = s, ""
	}
	labels := strings.Split(host, ".")
	for _, l := range labels {
		if !labelPattern.MatchString(l) {
			return "", errors.New("that is not a domain name; use something like ha.example.com")
		}
	}
	if len(labels) < 2 || len(host) > 180 || net.ParseIP(host) != nil {
		return "", errors.New("use a domain name of your own, like ha.example.com")
	}
	if d := hostOnly(dashboard); d == host || strings.HasSuffix(d, "."+host) {
		return "", fmt.Errorf("HassFleet itself is at %s, so it cannot give out names below %s. Use a name of its own, for example ha.%s", d, host, host)
	}
	if port == "" {
		return host, nil
	}
	if n, err := net.LookupPort("tcp", port); err != nil || n < 1 {
		return "", errors.New("the port is not valid")
	}
	return net.JoinHostPort(host, port), nil
}

// openName picks the first part of an instance's address from its name.
func openName(d *Data, in *Instance) string {
	base := strings.Trim(notInLabel.ReplaceAllString(labelReplacer.Replace(strings.ToLower(in.Name)), "-"), "-")
	if len(base) > 40 {
		base = strings.Trim(base[:40], "-")
	}
	if base == "" {
		base = "instance"
	}
	taken := func(n string) bool {
		if n == openTestName {
			return true
		}
		for _, x := range d.Instances {
			if x != in && x.OpenName == n {
				return true
			}
		}
		return false
	}
	name := base
	for i := 2; taken(name); i++ {
		name = fmt.Sprintf("%s-%d", base, i)
	}
	return name
}

// openAddress is where an instance opens: https, except on this machine.
func openAddress(domain, name string) string {
	scheme := "https"
	if isLocalName(hostOnly(domain)) {
		scheme = "http"
	}
	return scheme + "://" + name + "." + domain
}

// byHost sends requests for an instance's address to serveOpen and all
// others to the dashboard.
func (m *Manager) byHost(dashboard http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		domain := ""
		m.store.View(func(d *Data) { domain = hostOnly(d.OpenDomain) })
		if host := hostOnly(r.Host); domain != "" && (host == domain || strings.HasSuffix(host, "."+domain)) {
			m.serveOpen(w, r, strings.TrimSuffix(strings.TrimSuffix(host, domain), "."))
			return
		}
		dashboard.ServeHTTP(w, r)
	})
}

// ---- who may ----------------------------------------------------------------------

// mayOpen checks everything that must hold for a person to have an instance
// open. An offline instance is not an error here.
func (m *Manager) mayOpen(userID, instID string) error {
	var in Instance
	lv := lvlNone
	m.store.View(func(d *Data) {
		if p, u := d.instance(instID), d.userByID(userID); p != nil && u != nil && d.OpenDomain != "" {
			in, lv = *p, d.level(u, p)
		}
	})
	if lv < lvlManage {
		return openError("you may not open this instance")
	}
	if in.Mode == "direct" || !in.OpenOn {
		return openError("opening " + in.Name + " through HassFleet is switched off")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if l := m.live[instID]; l != nil && l.sess != nil && !l.opening {
		return openError("the connector on " + in.Name + " does not allow opening from HassFleet")
	}
	return nil
}

// closeOpen ends the sessions that match and returns how many.
func (m *Manager) closeOpen(match func(s *openSession) bool) int {
	o := m.opener
	o.mu.Lock()
	defer o.mu.Unlock()
	n := 0
	for k, s := range o.byKey {
		if match(s) {
			s.end()
			delete(o.byKey, k)
			n++
		}
	}
	return n
}

// sweepOpen ends sessions that are over: too old, not used, or of someone who
// may no longer open the instance.
func (m *Manager) sweepOpen(now time.Time) {
	o := m.opener
	type who struct{ user, inst string }
	list := map[who]bool{}
	o.mu.Lock()
	for t, k := range o.tickets {
		if now.After(k.expires) {
			delete(o.tickets, t)
		}
	}
	for _, s := range o.byKey {
		list[who{s.user, s.inst}] = true
	}
	o.mu.Unlock()
	if len(list) == 0 {
		return
	}
	for w := range list {
		list[w] = m.mayOpen(w.user, w.inst) == nil
	}
	m.closeOpen(func(s *openSession) bool {
		ok, known := list[who{s.user, s.inst}]
		return known && !ok || s.over(now)
	})
}

func (s *openSession) over(now time.Time) bool {
	return now.Sub(s.started) > absTimeout || s.busy == 0 && now.Sub(s.seen) > idleTimeout
}

// dropUser ends all sessions of a user, on the dashboard and on instances,
// except those of keep.
func (m *Manager) dropUser(userID, keep string) {
	m.sessions.dropUser(userID, keep)
	m.closeOpen(func(s *openSession) bool { return s.user == userID && s.parent != keep })
}

// ---- the instance's address ---------------------------------------------------------

func (m *Manager) serveOpen(w http.ResponseWriter, r *http.Request, name string) {
	if strings.HasPrefix(r.URL.Path, openPath) {
		m.serveOpenOwn(w, r, name)
		return
	}
	// Without a service worker the browser always asks HassFleet, so it does
	// not show stored pages of an instance after the session has ended.
	if r.Header.Get("Service-Worker") != "" {
		http.NotFound(w, r)
		return
	}
	if !fromOwnPage(r) {
		openRefuse(w, r, http.StatusForbidden, "Not allowed", "Another website asked for this.")
		return
	}
	s, id := m.openSessionFor(r, name)
	if s == nil {
		openRefuse(w, r, http.StatusForbidden, "Open it from HassFleet", "Go to the instance in HassFleet and choose Open. You are asked to do that again when you log out of HassFleet, after 30 minutes without use and after 12 hours.")
		return
	}
	if err := m.mayOpen(s.user, id); err != nil {
		m.closeOpen(func(x *openSession) bool { return x == s })
		openRefuse(w, r, http.StatusForbidden, "Home Assistant cannot be opened", sentence(err.Error()))
		return
	}
	o := m.opener
	o.mu.Lock()
	s.busy++
	o.mu.Unlock()
	defer func() {
		o.mu.Lock()
		s.busy--
		s.seen = time.Now()
		o.mu.Unlock()
	}()
	ctx, cancel := context.WithDeadline(context.WithValue(r.Context(), openKey, id), s.started.Add(absTimeout))
	defer cancel()
	defer context.AfterFunc(s.ctx, cancel)()
	// Home Assistant decides how long a request takes: uploads, downloads,
	// camera images and its websocket.
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})
	o.proxy.ServeHTTP(w, r.WithContext(ctx))
}

// fromOwnPage tells whether a request comes from the instance's own pages, or
// is someone following a link. Instances share a domain, so the browser sends
// the cookie along when a page of one instance asks something of another.
func fromOwnPage(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "same-origin", "none":
		return true
	case "": // a browser that does not say, or no browser
		origin := r.Header.Get("Origin")
		u, err := url.Parse(origin)
		return origin == "" || err == nil && u.Host == r.Host
	}
	return r.Method == http.MethodGet && r.Header.Get("Sec-Fetch-Mode") == "navigate" && r.Header.Get("Sec-Fetch-Dest") == "document"
}

// openSessionFor returns the session of a request to an instance's address,
// and the instance.
func (m *Manager) openSessionFor(r *http.Request, name string) (*openSession, string) {
	id := ""
	m.store.View(func(d *Data) {
		for _, in := range d.Instances {
			if name != "" && in.OpenName == name {
				id = in.ID
			}
		}
	})
	cookie := openCookiePlain
	if secureRequest(r) {
		cookie = openCookieSecure
	}
	c, err := r.Cookie(cookie)
	if id == "" || err != nil {
		return nil, ""
	}
	o := m.opener
	o.mu.Lock()
	defer o.mu.Unlock()
	s := o.byKey[hashKey(c.Value)]
	if s == nil || s.inst != id || s.over(time.Now()) {
		return nil, ""
	}
	s.seen = time.Now()
	return s, id
}

// serveOpenOwn answers the few pages HassFleet itself has on these addresses.
func (m *Manager) serveOpenOwn(w http.ResponseWriter, r *http.Request, name string) {
	secure := secureRequest(r) || isLocalName(hostOnly(r.Host))
	const needHTTPS = "This address was opened without HTTPS, or your reverse proxy does not tell HassFleet that it uses HTTPS (X-Forwarded-Proto)."
	switch strings.TrimPrefix(r.URL.Path, openPath) {
	case "test":
		if !secure {
			openPage(w, http.StatusOK, "Almost there", needHTTPS, "")
			return
		}
		how := " over HTTPS"
		if !secureRequest(r) {
			how = "" // on this machine
		}
		openPage(w, http.StatusOK, "It works", "Names below "+strings.TrimPrefix(hostOnly(r.Host), name+".")+" reach HassFleet"+how+". You can close this page.", "")
	case "enter":
		if r.Method != http.MethodPost {
			if !secure {
				openPage(w, http.StatusForbidden, "HTTPS is needed", needHTTPS, "")
				return
			}
			openPage(w, http.StatusOK, "Opening Home Assistant…", "", enterScript)
			return
		}
		m.enter(w, r, name, secure)
	default:
		http.NotFound(w, r)
	}
}

// enterScript exchanges the ticket behind the # for a cookie. What is behind
// the # is not sent to servers, so the ticket is in no log.
const enterScript = `const t=location.hash.slice(1);history.replaceState(null,"",location.pathname);
const say=(h,p)=>{document.querySelector("h1").textContent=h;document.querySelector("p").textContent=p};
fetch("/.hassfleet/enter",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({ticket:t})})
.then(async r=>{if(r.ok)location.replace("/");else say("Home Assistant cannot be opened",(await r.json()).error)})
.catch(()=>say("Home Assistant cannot be opened","HassFleet did not answer. Try again."));`

func (m *Manager) enter(w http.ResponseWriter, r *http.Request, name string, secure bool) {
	origin, err := url.Parse(r.Header.Get("Origin"))
	if err != nil || origin.Host != r.Host || !secure || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		writeErr(w, http.StatusForbidden, "This request did not come from HassFleet.")
		return
	}
	var req struct {
		Ticket string `json:"ticket"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	o := m.opener
	o.mu.Lock()
	t, ok := o.tickets[hashKey(req.Ticket)]
	delete(o.tickets, hashKey(req.Ticket))
	o.mu.Unlock()
	var in Instance
	m.store.View(func(d *Data) {
		if p := d.instance(t.inst); p != nil {
			in = *p
		}
	})
	if !ok || time.Now().After(t.expires) || in.OpenName != name || name == "" {
		writeErr(w, http.StatusForbidden, "This link was used or is too old. Choose Open in HassFleet again.")
		return
	}
	if err := m.mayOpen(t.user, t.inst); err != nil {
		writeErr(w, http.StatusForbidden, sentence(err.Error()))
		return
	}
	// A browser that has it open already keeps its session, so that other
	// tabs stay connected.
	if s, _ := m.openSessionFor(r, name); s == nil || s.user != t.user || s.parent != t.parent {
		token, now := randomToken(32), time.Now()
		s := &openSession{inst: t.inst, user: t.user, name: t.name, parent: t.parent, started: now, seen: now}
		s.ctx, s.end = context.WithCancel(context.Background())
		o.mu.Lock()
		o.byKey[hashKey(token)] = s
		o.mu.Unlock()
		c := &http.Cookie{Name: openCookiePlain, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode}
		if secureRequest(r) {
			c.Name, c.Secure = openCookieSecure, true
		}
		http.SetCookie(w, c)
		m.addEvent(Event{Level: "info", Instance: in.Name, InstID: in.ID, Text: "Home Assistant opened through HassFleet", User: t.name, IP: clientIP(r)})
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// openRefuse tells why a request is not passed on. Home Assistant's pages
// must not take it for an answer about their own login (401 or 403), or they
// would throw that login away.
func openRefuse(w http.ResponseWriter, r *http.Request, code int, title, text string) {
	if r.Method == http.MethodGet && r.Header.Get("Upgrade") == "" && strings.Contains(r.Header.Get("Accept"), "text/html") {
		openPage(w, code, title, text, "")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, text, http.StatusServiceUnavailable)
}

var openPageHTML = template.Must(template.New("open").Parse(`<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><meta name="color-scheme" content="light dark"><title>{{.Title}} · HassFleet</title>
<style>body{margin:0;min-height:100vh;display:grid;place-items:center;font:16px/1.5 Roboto,system-ui,sans-serif;background:Canvas;color:CanvasText}main{max-width:460px;padding:24px;text-align:center}h1{font-size:24px;font-weight:400;margin:0 0 8px}p{margin:0;opacity:.75}</style></head>
<body><main><h1>{{.Title}}</h1><p>{{.Text}}</p></main>{{if .Script}}<script nonce="{{.Nonce}}">{{.Script}}</script>{{end}}</body></html>
`))

func openPage(w http.ResponseWriter, code int, title, text, script string) {
	nonce := randomToken(12)
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'nonce-"+nonce+"'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(code)
	_ = openPageHTML.Execute(w, struct {
		Title, Text, Nonce string
		Script             template.JS
	}{title, text, nonce, template.JS(script)}) //nolint:gosec // our own constant
}

// ---- API on the dashboard ---------------------------------------------------------------

type openView struct {
	Domain  bool       `json:"domain"`  // an admin set the domain
	Allowed bool       `json:"allowed"` // by the owner, in the connector
	On      bool       `json:"on"`
	Since   *time.Time `json:"since,omitempty"`
	Address string     `json:"address,omitempty"`
	Now     []openNow  `json:"now"`
}

type openNow struct {
	Name  string    `json:"name"`
	Since time.Time `json:"since"`
}

// openViewOf is part of view for people who may manage the instance. allowed
// is what the connector said.
func (m *Manager) openViewOf(in Instance, allowed bool) *openView {
	v := &openView{Allowed: allowed, On: in.OpenOn, Since: in.OpenSince, Now: []openNow{}}
	m.store.View(func(d *Data) {
		if v.Domain = d.OpenDomain != ""; v.Domain && in.OpenName != "" {
			v.Address = openAddress(d.OpenDomain, in.OpenName)
		}
	})
	now := time.Now()
	m.opener.mu.Lock()
	defer m.opener.mu.Unlock()
	for _, s := range m.opener.byKey {
		if s.inst == in.ID && !s.over(now) {
			v.Now = append(v.Now, openNow{s.name, s.started})
		}
	}
	return v
}

// apiOpen gives a ticket to open the instance.
func (m *Manager) apiOpen(w http.ResponseWriter, r *http.Request) {
	in, _, ok := m.need(w, r, lvlManage)
	if !ok {
		return
	}
	u := currentUser(r)
	if err := m.mayOpen(u.ID, in.ID); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	m.mu.Lock()
	online := m.getLive(in.ID).sess != nil
	m.mu.Unlock()
	if !online {
		writeErr(w, http.StatusConflict, in.Name+" is offline")
		return
	}
	ticket := randomToken(32)
	o := m.opener
	o.mu.Lock()
	o.tickets[hashKey(ticket)] = openTicket{inst: in.ID, user: u.ID, name: u.Name, parent: u.Token, expires: time.Now().Add(ticketLife)}
	o.mu.Unlock()
	address := ""
	m.store.View(func(d *Data) { address = openAddress(d.OpenDomain, in.OpenName) })
	writeJSON(w, http.StatusOK, map[string]string{"url": address + openPath + "enter#" + ticket})
}

// apiOpenSwitch switches opening an instance on or off.
func (m *Manager) apiOpenSwitch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		On bool `json:"on"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	in, _, ok := m.need(w, r, lvlManage)
	if !ok {
		return
	}
	err := m.store.Update(func(d *Data) error {
		p := d.instance(in.ID)
		if p == nil {
			return errors.New("unknown instance")
		}
		if req.On {
			if p.Mode == "direct" {
				return errors.New("this only works for instances with a connector")
			}
			if d.OpenDomain == "" {
				return errors.New("an admin must first set the domain under Settings › Connectors")
			}
			if p.OpenName == "" {
				p.OpenName = openName(d, p)
			}
			now := time.Now().UTC()
			p.OpenSince = &now
		}
		p.OpenOn = req.On
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.On {
		m.audit(r, "info", in.Name, "Opening through HassFleet switched on")
	} else {
		m.closeOpen(func(s *openSession) bool { return s.inst == in.ID })
		m.audit(r, "info", in.Name, "Opening through HassFleet switched off")
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// apiOpenClose ends all sessions on an instance.
func (m *Manager) apiOpenClose(w http.ResponseWriter, r *http.Request) {
	in, _, ok := m.need(w, r, lvlManage)
	if !ok {
		return
	}
	n := m.closeOpen(func(s *openSession) bool { return s.inst == in.ID })
	if n > 0 {
		m.audit(r, "info", in.Name, "Home Assistant closed for everyone who had it open through HassFleet")
	}
	writeJSON(w, http.StatusOK, map[string]int{"closed": n})
}

// apiOpenDomain sets the domain instances get their address below.
func (m *Manager) apiOpenDomain(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Domain string `json:"domain"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	domain, err := cleanDomain(req.Domain, r.Host)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	changed := false
	_ = m.store.Update(func(d *Data) error {
		changed, d.OpenDomain = d.OpenDomain != domain, domain
		return nil
	})
	if changed {
		m.closeOpen(func(*openSession) bool { return true })
		if domain == "" {
			m.audit(r, "info", "", "Domain for opening Home Assistant removed")
		} else {
			m.audit(r, "info", "", "Domain for opening Home Assistant set to "+domain)
		}
	}
	out := map[string]string{"domain": domain}
	if domain != "" {
		out["test"] = openAddress(domain, openTestName) + openPath + "test"
	}
	writeJSON(w, http.StatusOK, out)
}
