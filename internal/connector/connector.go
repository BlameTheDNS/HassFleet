// Package connector is the part that runs next to one Home Assistant. It dials
// out to the HassFleet manager and answers only the operations in package
// proto. What reaches further, copying backups and opening Home Assistant in
// the browser, works only when the owner of the instance switched it on here.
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

	"github.com/BlameTheDNS/HassFleet/internal/enroll"
	"github.com/BlameTheDNS/HassFleet/internal/ha"
	"github.com/BlameTheDNS/HassFleet/internal/proto"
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
	// AllowBackupCopies lets the manager download backups. The owner of the
	// instance switches it on in the connector's own configuration, so a
	// manager cannot.
	AllowBackupCopies bool
	// AllowOpening lets people open this Home Assistant through the manager,
	// switched on in the same place. See open.go.
	AllowOpening bool

	mu         sync.Mutex
	installing bool
	openOnce   sync.Once
	opener     *opener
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
		InstanceID: c.Key.InstanceID, Mode: c.Mode, BackupCopies: c.AllowBackupCopies, Opening: c.AllowOpening,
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
	taken := false
	defer func() {
		if !taken {
			stream.Close()
		}
	}()
	_ = stream.SetDeadline(time.Now().Add(2 * time.Minute))
	var req proto.Request
	if err := proto.Read(stream, &req); err != nil {
		return
	}
	switch req.Op {
	case proto.OpBackup:
		_ = stream.SetDeadline(time.Now().Add(backupWait + time.Minute))
	case proto.OpBackupDownload:
		_ = stream.SetDeadline(time.Now().Add(downloadWait))
		c.sendBackup(stream, req)
		return
	case proto.OpOpen:
		taken = c.takeOpen(stream)
		return
	}
	_ = proto.Write(stream, c.serve(req))
}

// How long a backup and a download may take.
const (
	backupWait   = 60 * time.Minute
	downloadWait = 6 * time.Hour
)

// sendBackup answers OpBackupDownload: a Response, then the backup itself.
func (c *Connector) sendBackup(stream net.Conn, req proto.Request) {
	if !c.AllowBackupCopies {
		_ = proto.Write(stream, proto.Response{Error: errCopiesOff})
		return
	}
	if !ha.ValidBackupRef(req.BackupID, req.Agent) {
		_ = proto.Write(stream, proto.Response{Error: "unknown backup"})
		return
	}
	log.Printf("sending backup %s to the manager", req.BackupID)
	// The answer goes out with the first bytes, so a refusal from Home
	// Assistant can still be told.
	w := &startWriter{stream: stream}
	ctx, cancel := context.WithTimeout(context.Background(), downloadWait)
	defer cancel()
	n, err := c.Client.DownloadBackup(ctx, req.BackupID, req.Agent, w)
	if err != nil {
		if !w.started {
			_ = proto.Write(stream, proto.Response{Error: err.Error()})
		}
		log.Printf("sending backup %s: %v", req.BackupID, err)
		return
	}
	if !w.started {
		_ = proto.Write(stream, proto.Response{OK: true})
	}
	log.Printf("sent backup %s (%d bytes)", req.BackupID, n)
}

// errCopiesOff is the answer when the owner did not allow backup copies.
const errCopiesOff = "copying backups is switched off in the HassFleet Connector on this instance"

// startWriter writes the OK answer before the first bytes of the backup.
type startWriter struct {
	stream  net.Conn
	started bool
}

func (w *startWriter) Write(p []byte) (int, error) {
	if !w.started {
		w.started = true
		if err := proto.Write(w.stream, proto.Response{OK: true}); err != nil {
			return 0, err
		}
	}
	return w.stream.Write(p)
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
	case proto.OpLogs:
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		logs, err := c.Client.Logs(ctx)
		if err != nil {
			return proto.Response{Error: err.Error()}
		}
		return proto.Response{OK: true, Logs: logs}
	case proto.OpBackup:
		if !ha.ValidBackup(req.BackupKind) {
			return proto.Response{Error: "unknown kind of backup"}
		}
		log.Printf("making a backup: %s", req.BackupKind)
		ctx, cancel := context.WithTimeout(context.Background(), backupWait)
		defer cancel()
		b, err := c.Client.Backup(ctx, req.BackupKind)
		if err != nil {
			log.Printf("backup: %v", err)
			return proto.Response{Error: err.Error()}
		}
		log.Printf("backup %s made", b.ID)
		return proto.Response{OK: true, Backup: b}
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
