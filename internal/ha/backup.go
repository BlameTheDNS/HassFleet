package ha

// Backups: list them, make one now, and download one as Home Assistant
// stores it (still encrypted when it is protected).

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Kinds of backup Backup can make.
const (
	BackupAuto = "auto" // like the automatic backups: their contents, locations and key
	BackupCore = "core" // Home Assistant only: settings and history, no apps or media
)

// ValidBackup tells whether kind is one of the Backup kinds.
func ValidBackup(kind string) bool { return kind == BackupAuto || kind == BackupCore }

// BackupEntry is one backup Home Assistant knows about.
type BackupEntry struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Date      time.Time `json:"date"`
	Size      int64     `json:"size"` // bytes
	Protected bool      `json:"protected"`
	Automatic bool      `json:"automatic"`
	// Agent is the backup location on the instance itself it can be
	// downloaded from, such as "hassio.local"; empty when it is only stored
	// elsewhere.
	Agent string `json:"agent,omitempty"`
}

var (
	backupIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	agentPattern    = regexp.MustCompile(`^[a-z0-9_]{1,64}\.[a-z0-9_]{1,64}$`)
)

// ValidBackupRef tells whether a backup ID and location look like Home
// Assistant's own.
func ValidBackupRef(id, agent string) bool {
	return backupIDPattern.MatchString(id) && agentPattern.MatchString(agent)
}

type backupInfoRaw struct {
	Backups []struct {
		BackupID              string `json:"backup_id"`
		Name                  string `json:"name"`
		Date                  string `json:"date"`
		WithAutomaticSettings *bool  `json:"with_automatic_settings"`
		Agents                map[string]struct {
			Protected bool  `json:"protected"`
			Size      int64 `json:"size"`
		} `json:"agents"`
	} `json:"backups"`
	State           string `json:"state"`
	LastActionEvent *struct {
		ManagerState string `json:"manager_state"`
		State        string `json:"state"`
		Reason       string `json:"reason"`
	} `json:"last_action_event"`
}

func readBackupInfo(ws *wsConn) (*backupInfoRaw, error) {
	var bi backupInfoRaw
	if err := ws.call(map[string]any{"type": "backup/info"}, &bi); err != nil {
		return nil, err
	}
	return &bi, nil
}

// localAgent picks the location on the instance itself.
func localAgent(agents []string) string {
	for _, want := range []string{"hassio.local", "backup.local"} {
		for _, a := range agents {
			if a == want {
				return a
			}
		}
	}
	for _, a := range agents {
		if strings.HasSuffix(a, ".local") {
			return a
		}
	}
	return ""
}

// entries lists the backups, newest first.
func (bi *backupInfoRaw) entries() []BackupEntry {
	out := make([]BackupEntry, 0, len(bi.Backups))
	for _, b := range bi.Backups {
		d, err := time.Parse(time.RFC3339Nano, b.Date)
		if err != nil {
			continue
		}
		e := BackupEntry{ID: b.BackupID, Name: b.Name, Date: d.UTC(), Automatic: b.WithAutomaticSettings != nil && *b.WithAutomaticSettings}
		var agents []string
		for a, st := range b.Agents {
			agents = append(agents, a)
			if st.Size > e.Size {
				e.Size = st.Size
			}
			e.Protected = e.Protected || st.Protected
		}
		sort.Strings(agents)
		if e.Agent = localAgent(agents); e.Agent != "" {
			e.Size, e.Protected = b.Agents[e.Agent].Size, b.Agents[e.Agent].Protected
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date.After(out[j].Date) })
	return out
}

// lastFailure is the reason the last backup failed, if the last thing the
// backup manager did was a backup that failed.
func (bi *backupInfoRaw) lastFailure() string {
	if e := bi.LastActionEvent; e != nil && e.ManagerState == "create_backup" && e.State == "failed" {
		if e.Reason != "" {
			return strings.ReplaceAll(e.Reason, "_", " ")
		}
		return "unknown reason"
	}
	return ""
}

// BackupPoll is how often Backup asks whether the backup is done.
var BackupPoll = 3 * time.Second

// Backup makes a backup and waits until Home Assistant is done with it.
func (c *Client) Backup(ctx context.Context, kind string) (*BackupEntry, error) {
	if !ValidBackup(kind) {
		return nil, errors.New("unknown kind of backup")
	}
	ws, err := c.dialWS(ctx)
	if err != nil {
		return nil, err
	}
	defer ws.c.Close()
	before, err := readBackupInfo(ws)
	if err != nil {
		return nil, refused(err)
	}
	if before.State != "" && before.State != "idle" {
		return nil, errors.New("Home Assistant is already busy with a backup or restore")
	}
	had := map[string]bool{}
	for _, b := range before.Backups {
		had[b.BackupID] = true
	}

	start := time.Now()
	if kind == BackupAuto {
		err = ws.call(map[string]any{"type": "backup/generate_with_automatic_settings"}, nil)
	} else {
		var cfg struct {
			Config struct {
				CreateBackup struct {
					AgentIDs []string `json:"agent_ids"`
					Password *string  `json:"password"`
				} `json:"create_backup"`
			} `json:"config"`
		}
		if err := ws.call(map[string]any{"type": "backup/config/info"}, &cfg); err != nil {
			return nil, refused(err)
		}
		agents := cfg.Config.CreateBackup.AgentIDs
		if len(agents) == 0 {
			var ai struct {
				Agents []struct {
					AgentID string `json:"agent_id"`
				} `json:"agents"`
			}
			if err := ws.call(map[string]any{"type": "backup/agents/info"}, &ai); err == nil {
				var ids []string
				for _, a := range ai.Agents {
					ids = append(ids, a.AgentID)
				}
				if a := localAgent(ids); a != "" {
					agents = []string{a}
				}
			}
		}
		if len(agents) == 0 {
			return nil, errors.New("Home Assistant has no place to store backups; set up backups in Home Assistant first (Settings › System › Backups)")
		}
		msg := map[string]any{
			"type": "backup/generate", "agent_ids": agents,
			"include_homeassistant": true, "include_database": true, "include_all_addons": false,
		}
		if p := cfg.Config.CreateBackup.Password; p != nil && *p != "" {
			msg["password"] = *p
		}
		err = ws.call(msg, nil)
	}
	if err != nil {
		if strings.Contains(err.Error(), "unknown_command") {
			return nil, errors.New("this Home Assistant is too old to make backups from HassFleet (2025.1 or newer is needed)")
		}
		return nil, fmt.Errorf("Home Assistant did not start the backup: %w", refused(err))
	}

	sawBusy := false
	for {
		select {
		case <-ctx.Done():
			return nil, errors.New("the backup was still running when HassFleet stopped waiting")
		case <-time.After(BackupPoll):
		}
		bi, err := readBackupInfo(ws)
		if err != nil {
			return nil, err
		}
		if bi.State != "" && bi.State != "idle" {
			sawBusy = true
			continue
		}
		for _, e := range bi.entries() {
			if !had[e.ID] {
				return &e, nil
			}
		}
		// A quick backup can start and fail between two looks.
		if why := bi.lastFailure(); why != "" && (sawBusy || why != before.lastFailure()) {
			return nil, errors.New("the backup failed: " + why)
		}
		if sawBusy || time.Since(start) > 30*time.Second {
			return nil, errors.New("Home Assistant made no backup; check its log")
		}
	}
}

// refused makes Home Assistant's answer to a non-admin user readable.
func refused(err error) error {
	if strings.HasPrefix(err.Error(), "unauthorized") {
		return errors.New("only an administrator can make backups in Home Assistant")
	}
	return err
}

// DownloadBackup copies a backup, as Home Assistant stores it, to w.
func (c *Client) DownloadBackup(ctx context.Context, id, agent string, w io.Writer) (int64, error) {
	if !ValidBackupRef(id, agent) {
		return 0, errors.New("unknown backup")
	}
	u := c.BaseURL + "/api/backup/download/" + url.PathEscape(id) + "?agent_id=" + url.QueryEscape(agent)
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return 0, errors.New("Home Assistant only lets an administrator download backups")
	case resp.StatusCode == http.StatusNotFound:
		return 0, errors.New("Home Assistant no longer has this backup")
	case resp.StatusCode >= 300:
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return 0, fmt.Errorf("Home Assistant refused the download: %d %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	return io.Copy(w, resp.Body)
}
