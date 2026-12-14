// Package proto holds the messages the manager and the connectors exchange
// over the control link, and the framing used to send them.
//
// Every message is one JSON document preceded by a 4-byte big-endian length.
// A connector never proxies arbitrary HTTP: the manager can only ask for the
// operations defined here, so a compromised manager cannot control devices or
// change configuration on an instance.
package proto

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"

	"github.com/MiranoVerhoef/HassFleet/internal/ha"
)

// ProtocolVersion is bumped when messages change incompatibly.
const ProtocolVersion = 1

const maxFrame = 8 << 20

// Operations a manager may request from a connector.
const (
	OpPing    = "ping"
	OpStatus  = "status"
	OpInstall = "install"
	// Since connector 0.5.0: list notify services, and send a message with
	// one of them. Nothing else in the notify domain or elsewhere.
	OpNotifyServices = "notify_services"
	OpNotify         = "notify"
	// Since connector 0.6.0: look for new versions now (reload the app
	// store, refresh update entities).
	OpCheckUpdates = "check_updates"
	// Since connector 0.7.0: skip the current version of updates.
	OpSkip = "skip"
	// Since connector 0.8.0: restart Home Assistant (also in safe mode) or
	// reboot the machine; Request.Restart says which.
	OpRestart = "restart"
	// Since connector 0.9.0: read the system log; make a backup and wait
	// for it (Request.BackupKind); and send a backup as Home Assistant
	// stores it (Request.BackupID and Agent). A download is answered with a
	// Response and then the backup's bytes on the same stream; the connector
	// only sends backups when its owner switched that on.
	OpLogs           = "logs"
	OpBackup         = "backup"
	OpBackupDownload = "backup_download"
)

// Hello is the first message a connector sends after the TLS handshake.
// A new connector sends the one-time Code from its connection key; after
// that it authenticates with the Token the manager handed out.
type Hello struct {
	Protocol   int    `json:"protocol"`
	Version    string `json:"version"`
	InstanceID string `json:"instance_id"`
	Code       string `json:"code,omitempty"`
	Token      string `json:"token,omitempty"`
	Hostname   string `json:"hostname,omitempty"`
	Mode       string `json:"mode,omitempty"` // "app" or "docker"
	// BackupCopies is set when the connector's owner allows HassFleet to
	// copy backups (since 0.9.0).
	BackupCopies bool `json:"backup_copies,omitempty"`
}

// Welcome is the manager's answer to Hello.
type Welcome struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
	Name  string `json:"name,omitempty"`
	// Token is only set on first enrollment; the connector must store it.
	Token string `json:"token,omitempty"`
}

// Request is sent by the manager on a new stream.
type Request struct {
	Op        string   `json:"op"`
	EntityIDs []string `json:"entity_ids,omitempty"`
	Backup    bool     `json:"backup,omitempty"`
	Service   string   `json:"service,omitempty"` // OpNotify: notify service name
	Title     string   `json:"title,omitempty"`
	Message   string   `json:"message,omitempty"`
	Restart   string   `json:"restart,omitempty"` // OpRestart: core, safe_mode or host
	// OpBackup: auto or core. OpBackupDownload: which backup, from where.
	BackupKind string `json:"backup_kind,omitempty"`
	BackupID   string `json:"backup_id,omitempty"`
	Agent      string `json:"agent,omitempty"`
}

// Response answers one Request.
type Response struct {
	OK     bool       `json:"ok"`
	Error  string     `json:"error,omitempty"`
	Status *ha.Status `json:"status,omitempty"`
	// OpNotifyServices
	Services []string `json:"services,omitempty"`
	// OpLogs
	Logs []ha.LogEntry `json:"logs,omitempty"`
	// OpBackup: the backup that was made.
	Backup *ha.BackupEntry `json:"backup,omitempty"`
}

// Write sends v as one length-prefixed JSON frame.
func Write(w io.Writer, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(raw) > maxFrame {
		return errors.New("proto: message too large")
	}
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(raw)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err = w.Write(raw)
	return err
}

// Read receives one frame into v.
func Read(r io.Reader, v any) error {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n == 0 || n > maxFrame {
		return errors.New("proto: bad frame size")
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return err
	}
	return json.Unmarshal(buf, v)
}
