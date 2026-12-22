package connector

// Opening Home Assistant through HassFleet. The manager sends the browser's
// requests over the link, and this passes them on to Home Assistant, only
// that one and only when the owner of the instance allowed it. Home Assistant
// still asks for its own login: the connector never adds its own token.

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/BlameTheDNS/HassFleet/internal/proto"
)

const (
	errOpenOff     = "opening is switched off in the HassFleet Connector on this instance"
	errOpenTrusted = "Home Assistant lets the connector's address log in without a password (trusted_networks), so anyone who opens it through HassFleet would be let in. Take the connector's network out of trusted_networks first"
	errOpenBanned  = "Home Assistant blocks the connector's address after failed logins. Remove it from ip_bans.yaml and restart Home Assistant"
	errOpenSetup   = "Home Assistant is not set up yet"

	openCheckEvery = time.Minute
)

// opener passes requests from people on to Home Assistant.
type opener struct {
	c     *Connector
	conns chan net.Conn

	mu      sync.Mutex
	target  *url.URL
	checked time.Time
	problem error

	client *http.Client
	proxy  *httputil.ReverseProxy
}

func newOpener(c *Connector) *opener {
	o := &opener{c: c, conns: make(chan net.Conn)}
	tr := &http.Transport{
		DialContext:         (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		TLSHandshakeTimeout: 10 * time.Second,
		DisableCompression:  true, // as Home Assistant sent it
		MaxIdleConnsPerHost: 32,
		IdleConnTimeout:     time.Minute,
	}
	if c.Client.SupervisorURL != "" {
		// On the same machine, where Home Assistant's certificate has the
		// name people use from outside.
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12} //nolint:gosec
	}
	o.client = &http.Client{Transport: tr, Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	quiet := log.New(io.Discard, "", 0)
	o.proxy = &httputil.ReverseProxy{
		Transport: tr,
		ErrorLog:  quiet,
		Rewrite: func(pr *httputil.ProxyRequest) {
			o.mu.Lock()
			target := o.target
			o.mu.Unlock()
			pr.Out.URL.Scheme, pr.Out.URL.Host = target.Scheme, target.Host
			pr.Out.URL.RawQuery = pr.In.URL.RawQuery
			pr.Out.Host = target.Host
			if c.Client.SupervisorURL != "" {
				// Straight to Home Assistant, whose apps compare the name with
				// the page's address. Elsewhere a reverse proxy may be between,
				// which knows only its own name.
				pr.Out.Host = pr.In.Host
			}
			dropProxyHeaders(pr.Out.Header)
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			refuse(w, "Home Assistant does not answer")
		},
	}
	srv := &http.Server{Handler: o, ReadHeaderTimeout: time.Minute, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 1 << 16, ErrorLog: quiet}
	go func() { _ = srv.Serve(connList{o.conns}) }()
	return o
}

// connList gives the streams from the manager to the HTTP server.
type connList struct{ conns chan net.Conn }

func (l connList) Accept() (net.Conn, error) { return <-l.conns, nil }
func (l connList) Close() error              { return nil }
func (l connList) Addr() net.Addr            { return &net.TCPAddr{} }

// refuse tells the manager why, in a header that it shows to the person.
func refuse(w http.ResponseWriter, why string) {
	w.Header().Set(proto.OpenErrorHeader, why)
	http.Error(w, why, http.StatusServiceUnavailable)
}

func (o *opener) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect || !strings.HasPrefix(r.URL.Path, "/") {
		refuse(w, "request not allowed")
		return
	}
	if err := o.check(); err != nil {
		refuse(w, err.Error())
		return
	}
	o.proxy.ServeHTTP(w, r)
}

// dropProxyHeaders removes headers that say who or where the browser is. If
// Home Assistant trusts the connector's address as a proxy it would believe
// them, and could let someone in without a password.
func dropProxyHeaders(h http.Header) {
	for k := range h {
		l := strings.ToLower(k)
		for _, p := range []string{"x-forwarded", "forwarded", "x-real-ip", "x-client-ip", "x-cluster-client-ip", "true-client-ip", "cf-", "x-remote-", "x-ingress-", "x-supervisor-", "x-hassio-", "x-hass-"} {
			if strings.HasPrefix(l, p) {
				delete(h, k)
				break
			}
		}
	}
}

// check finds Home Assistant and makes sure that it asks everyone who comes
// from the connector's address for a login. The outcome holds for a minute.
func (o *opener) check() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if time.Since(o.checked) < openCheckEvery {
		return o.problem
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	target, err := o.c.Client.CoreURL(ctx)
	if err == nil {
		err = o.askLogin(ctx, target)
	}
	if o.problem = err; err != nil {
		log.Printf("not opening Home Assistant: %v", err)
		// Try again soon: it may just be starting.
		o.checked = time.Now().Add(5*time.Second - openCheckEvery)
		return err
	}
	o.target, o.checked = target, time.Now()
	return nil
}

// askLogin reads the ways to log in that Home Assistant offers to the
// connector's address.
func (o *opener) askLogin(ctx context.Context, target *url.URL) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.JoinPath("/auth/providers").String(), nil)
	if err != nil {
		return err
	}
	resp, err := o.client.Do(req)
	if err != nil {
		return errors.New("Home Assistant does not answer")
	}
	defer resp.Body.Close()
	var out struct {
		Providers []struct {
			Type string `json:"type"`
		} `json:"providers"`
		Code string `json:"code"`
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out)
	switch {
	case resp.StatusCode == http.StatusForbidden:
		return errors.New(errOpenBanned)
	case out.Code == "onboarding_required":
		return errors.New(errOpenSetup)
	case resp.StatusCode != http.StatusOK || err != nil || len(out.Providers) == 0:
		return errors.New("Home Assistant did not say how people log in")
	}
	for _, p := range out.Providers {
		if p.Type == "trusted_networks" {
			return errors.New(errOpenTrusted)
		}
	}
	return nil
}

// takeOpen answers OpOpen: after OK the stream carries HTTP. It reports
// whether the stream is now used for that.
func (c *Connector) takeOpen(stream net.Conn) bool {
	if !c.AllowOpening {
		_ = proto.Write(stream, proto.Response{Error: errOpenOff})
		return false
	}
	if proto.Write(stream, proto.Response{OK: true}) != nil {
		return false
	}
	_ = stream.SetDeadline(time.Time{})
	c.openOnce.Do(func() { c.opener = newOpener(c) })
	c.opener.conns <- stream
	return true
}
