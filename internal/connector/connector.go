// Package connector is the part that runs next to one Home Assistant. It dials
// out to the HassFleet manager and answers only the operations in package
// proto, so the manager can never do more than read status and install the
// updates the user picked.
package connector

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"log"
	"net"
	"os"
	"sync"
	"time"

	"github.com/hashicorp/yamux"

	"github.com/MiranoVerhoef/HassFleet/internal/enroll"
	"github.com/MiranoVerhoef/HassFleet/internal/ha"
	"github.com/MiranoVerhoef/HassFleet/internal/proto"
)

// ErrKeyRejected means the connection key itself was refused; retrying with
// the same key will not help.
var ErrKeyRejected = errors.New("connection key rejected")

type state struct {
	InstanceID string `json:"instance_id"`
	Code       string `json:"code"` // the enrollment code this token came from
	Token      string `json:"token"`
}

// Connector holds one connector's configuration.
type Connector struct {
	Key       enroll.Key
	Client    *ha.Client
	Mode      string // "app" or "docker"
	StatePath string
	Version   string

	mu         sync.Mutex
	installing bool
}

// Run keeps the connection to the manager up until ctx ends or the key is
// rejected.
func (c *Connector) Run(ctx context.Context) error {
	backoff := 2 * time.Second
	for ctx.Err() == nil {
		start := time.Now()
		err := c.RunOnce(ctx)
		if errors.Is(err, ErrKeyRejected) {
			return err
		}
		log.Printf("disconnected: %v", err)
		if time.Since(start) > time.Minute {
			backoff = 2 * time.Second
		}
		select {
		case <-ctx.Done():
		case <-time.After(backoff):
		}
		if backoff < 60*time.Second {
			backoff *= 2
		}
	}
	return ctx.Err()
}

func (c *Connector) loadState() state {
	var s state
	if raw, err := os.ReadFile(c.StatePath); err == nil {
		_ = json.Unmarshal(raw, &s)
	}
	return s
}

func (c *Connector) saveState(s state) error {
	raw, _ := json.MarshalIndent(s, "", "  ")
	tmp := c.StatePath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, c.StatePath)
}

// RunOnce connects, authenticates and serves requests until the link drops.
func (c *Connector) RunOnce(ctx context.Context) error {
	dialer := &tls.Dialer{
		NetDialer: &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second},
		Config:    enroll.PinnedTLS(c.Key.Fingerprint),
	}
	conn, err := dialer.DialContext(ctx, "tcp", c.Key.Address)
	if err != nil {
		return err
	}
	sess, err := yamux.Client(conn, yamux.DefaultConfig())
	if err != nil {
		conn.Close()
		return err
	}
	defer sess.Close()
	go func() {
		select {
		case <-ctx.Done():
			sess.Close()
		case <-sess.CloseChan():
		}
	}()

	st := c.loadState()
	hello := proto.Hello{
		Protocol: proto.ProtocolVersion, Version: c.Version,
		InstanceID: c.Key.InstanceID, Mode: c.Mode,
	}
	hello.Hostname, _ = os.Hostname()
	// A new key (different code or instance) means enrolling again.
	if st.Token != "" && st.InstanceID == c.Key.InstanceID && st.Code == c.Key.Code {
		hello.Token = st.Token
	} else {
		hello.Code = c.Key.Code
	}

	auth, err := sess.Open()
	if err != nil {
		return err
	}
	_ = auth.SetDeadline(time.Now().Add(20 * time.Second))
	if err := proto.Write(auth, hello); err != nil {
		return err
	}
	var w proto.Welcome
	if err := proto.Read(auth, &w); err != nil {
		return err
	}
	auth.Close()
	if !w.OK {
		if hello.Code != "" {
			return errors.Join(ErrKeyRejected, errors.New(w.Error+" (create a new key in HassFleet: Add instance or New connection key)"))
		}
		// The stored token was revoked; the next attempt uses the key's code.
		_ = os.Remove(c.StatePath)
		return errors.New("manager rejected the stored token: " + w.Error)
	}
	if w.Token != "" {
		if err := c.saveState(state{InstanceID: c.Key.InstanceID, Code: c.Key.Code, Token: w.Token}); err != nil {
			return err
		}
		log.Printf("enrolled as %q", w.Name)
	}
	log.Printf("connected to manager at %s as %q", c.Key.Address, w.Name)

	for {
		stream, err := sess.Accept()
		if err != nil {
			return err
		}
		go c.handle(stream)
	}
}

func (c *Connector) handle(stream net.Conn) {
	defer stream.Close()
	_ = stream.SetDeadline(time.Now().Add(2 * time.Minute))
	var req proto.Request
	if err := proto.Read(stream, &req); err != nil {
		return
	}
	_ = proto.Write(stream, c.serve(req))
}

func (c *Connector) serve(req proto.Request) proto.Response {
	switch req.Op {
	case proto.OpPing:
		return proto.Response{OK: true}
	case proto.OpStatus:
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		st, err := c.Client.Status(ctx)
		if err != nil {
			return proto.Response{Error: err.Error()}
		}
		return proto.Response{OK: true, Status: st}
	case proto.OpInstall:
		c.mu.Lock()
		if c.installing {
			c.mu.Unlock()
			return proto.Response{Error: "an update is already running on this instance"}
		}
		c.installing = true
		c.mu.Unlock()
		ids, backup := req.EntityIDs, req.Backup
		go func() {
			defer func() { c.mu.Lock(); c.installing = false; c.mu.Unlock() }()
			log.Printf("installing %v (backup first: %v)", ids, backup)
			if err := c.Client.Install(context.Background(), ids, backup); err != nil {
				log.Printf("install: %v", err)
				return
			}
			log.Printf("install finished")
		}()
		return proto.Response{OK: true}
	case proto.OpNotifyServices:
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		list, err := c.Client.NotifyServices(ctx)
		if err != nil {
			return proto.Response{Error: err.Error()}
		}
		return proto.Response{OK: true, Services: list}
	case proto.OpNotify:
		// Only notify.<service>, with a bounded title and message.
		if len(req.Title) > 200 || len(req.Message) > 4000 {
			return proto.Response{Error: "message too long"}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := c.Client.Notify(ctx, req.Service, req.Title, req.Message); err != nil {
			return proto.Response{Error: err.Error()}
		}
		return proto.Response{OK: true}
	case proto.OpCheckUpdates:
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
		defer cancel()
		if err := c.Client.CheckUpdates(ctx); err != nil {
			return proto.Response{Error: err.Error()}
		}
		return proto.Response{OK: true}
	case proto.OpRestart:
		if !ha.ValidRestart(req.Restart) {
			return proto.Response{Error: "unknown kind of restart"}
		}
		log.Printf("restarting: %s", req.Restart)
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		if err := c.Client.Restart(ctx, req.Restart); err != nil {
			return proto.Response{Error: err.Error()}
		}
		return proto.Response{OK: true}
	case proto.OpSkip:
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := c.Client.Skip(ctx, req.EntityIDs); err != nil {
			return proto.Response{Error: err.Error()}
		}
		return proto.Response{OK: true}
	}
	// Anything not listed above is refused: this is the allowlist.
	return proto.Response{Error: "operation not allowed"}
}
