package manager

// Backups: make one now (on one instance or several one after another),
// keep copies of them in HassFleet, and read the system log.
//
// Copies are stored as Home Assistant made them, so a protected backup
// stays encrypted with the instance's own key, under
// <data>/backups/<instance ID>/<backup ID>.tar with a .json next to it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/hashicorp/yamux"

	"github.com/BlameTheDNS/HassFleet/internal/ha"
	"github.com/BlameTheDNS/HassFleet/internal/proto"
)

// Variables so tests can shorten them.
var (
	backupWait = 65 * time.Minute // a backup that takes longer has failed
	copyWait   = 6 * time.Hour    // the same for a copy
	copyRetry  = 6 * time.Hour    // a failed copy is tried again after this
)

// maxKeepCopies is the most copies per instance the settings allow.
const maxKeepCopies = 50

var backupWhat = map[string]string{
	ha.BackupAuto: "Back up like the automatic backups",
	ha.BackupCore: "Back up Home Assistant only",
}

// Copy is a backup kept in HassFleet.
type Copy struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Date      time.Time `json:"date"`
	Size      int64     `json:"size"`
	Protected bool      `json:"protected"`
	Automatic bool      `json:"automatic"`
	CopiedAt  time.Time `json:"copied_at"`
	// Set by a check (see verify.go). Problem says what is wrong with it.
	SHA256    string    `json:"sha256,omitempty"`
	CheckedAt time.Time `json:"checked_at,omitzero"`
	Problem   string    `json:"problem,omitempty"`
}

// backupView is what the web page shows while a backup runs or waits.
type backupView struct {
	Kind   string    `json:"kind"`
	Since  time.Time `json:"since"`
	Queued bool      `json:"queued,omitempty"`
	Copy   bool      `json:"copy,omitempty"`
}

func (m *Manager) copyDir(id string) string {
	return filepath.Join(m.cfg.DataDir, "backups", id)
}

// loadCopies reads the copies on disk; partial downloads are removed.
func (m *Manager) loadCopies() {
	m.copies = map[string][]Copy{}
	dirs, _ := os.ReadDir(filepath.Join(m.cfg.DataDir, "backups"))
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		files, _ := os.ReadDir(m.copyDir(d.Name()))
		for _, f := range files {
			p := filepath.Join(m.copyDir(d.Name()), f.Name())
			if strings.HasSuffix(f.Name(), ".part") {
				_ = os.Remove(p)
				continue
			}
			if !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			raw, err := os.ReadFile(p)
			var c Copy
			if err != nil || json.Unmarshal(raw, &c) != nil {
				continue
			}
			if _, err := os.Stat(strings.TrimSuffix(p, ".json") + ".tar"); err == nil {
				m.copies[d.Name()] = append(m.copies[d.Name()], c)
			}
		}
		sortCopies(m.copies[d.Name()])
	}
}

func sortCopies(list []Copy) {
	sort.Slice(list, func(i, j int) bool { return list[i].Date.After(list[j].Date) })
}

// copiesOf returns the copies of one instance, newest first.
func (m *Manager) copiesOf(id string) []Copy {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Copy(nil), m.copies[id]...)
}

// hasCopy tells whether a backup was copied already. Call with m.mu held.
func (m *Manager) hasCopy(id, backupID string) bool {
	for _, c := range m.copies[id] {
		if c.ID == backupID {
			return true
		}
	}
	return false
}

// keepCopies is how many copies HassFleet keeps per instance.
func (m *Manager) keepCopies() int {
	n := 3
	m.store.View(func(d *Data) { n = d.KeepCopies })
	if n < 1 {
		n = 3
	}
	return n
}

// copyBackup downloads a backup into HassFleet, checks it and reports the
// result, then removes the oldest copies beyond the number to keep. It
// returns an error when there is no copy.
func (m *Manager) copyBackup(in Instance, b ha.BackupEntry) error {
	if b.Agent == "" {
		return errors.New("this backup is not stored on the instance itself, so HassFleet cannot copy it")
	}
	if !ha.ValidBackupRef(b.ID, b.Agent) {
		return errors.New("unknown backup")
	}
	dir := m.copyDir(in.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	part := filepath.Join(dir, b.ID+".tar.part")
	f, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), copyWait)
	defer cancel()
	var n int64
	if in.Mode == "direct" {
		var c *ha.Client
		if c, err = m.directClient(in); err == nil {
			n, err = c.DownloadBackup(ctx, b.ID, b.Agent, f)
		}
	} else {
		n, err = m.download(in, proto.Request{Op: proto.OpBackupDownload, BackupID: b.ID, Agent: b.Agent}, f)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && b.Size > 0 && n != b.Size {
		err = fmt.Errorf("the copy is incomplete (%s of %s)", sizeText(n), sizeText(b.Size))
	}
	if err != nil {
		_ = os.Remove(part)
		return err
	}
	tar := filepath.Join(dir, b.ID+".tar")
	if err := os.Rename(part, tar); err != nil {
		_ = os.Remove(part)
		return err
	}
	c := Copy{ID: b.ID, Name: b.Name, Date: b.Date, Size: n, Protected: b.Protected, Automatic: b.Automatic, CopiedAt: time.Now().UTC()}
	c.SHA256, c.Problem = copyProblem(checkBackupFile(tar))
	c.CheckedAt = time.Now().UTC()
	raw, _ := json.MarshalIndent(c, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, b.ID+".json"), raw, 0o600); err != nil {
		_ = os.Remove(tar)
		return err
	}
	keep := m.keepCopies()
	m.mu.Lock()
	list := append(m.copies[in.ID], c)
	sortCopies(list)
	list, drop := splitCopies(list, keep)
	m.copies[in.ID] = list
	m.mu.Unlock()
	for _, d := range drop {
		_ = os.Remove(filepath.Join(dir, d.ID+".tar"))
		_ = os.Remove(filepath.Join(dir, d.ID+".json"))
	}
	if c.Problem != "" {
		m.addEvent(Event{Level: "error", Instance: in.Name, InstID: in.ID, Kind: kindBackup,
			Text: damagedText(c) + ". The backup in Home Assistant may be damaged too; make a new one"})
		return nil
	}
	m.addEvent(Event{Level: "info", Instance: in.Name, InstID: in.ID, Text: fmt.Sprintf("Backup copied to HassFleet: %s (%s)", backupLabel(b), sizeText(n))})
	return nil
}

// splitCopies returns the copies to keep and those to remove. A damaged copy
// does not count, so it never pushes out one that still works.
func splitCopies(list []Copy, keep int) (kept, drop []Copy) {
	good, bad := 0, 0
	for _, c := range list {
		n := &good
		if c.Problem != "" {
			n = &bad
		}
		if good >= keep || *n >= keep {
			drop = append(drop, c)
			continue
		}
		*n++
		kept = append(kept, c)
	}
	return kept, drop
}

// pruneCopies applies a lower number to keep to all instances.
func (m *Manager) pruneCopies(keep int) {
	m.mu.Lock()
	var drop []string
	for id, list := range m.copies {
		kept, old := splitCopies(list, keep)
		for _, d := range old {
			drop = append(drop, filepath.Join(m.copyDir(id), d.ID))
		}
		m.copies[id] = kept
	}
	m.mu.Unlock()
	for _, p := range drop {
		_ = os.Remove(p + ".tar")
		_ = os.Remove(p + ".json")
	}
}

// removeCopies deletes the copies of a removed instance.
func (m *Manager) removeCopies(id string) {
	m.mu.Lock()
	delete(m.copies, id)
	m.mu.Unlock()
	_ = os.RemoveAll(m.copyDir(id))
}

// download asks a connector for a backup and writes it to w.
func (m *Manager) download(in Instance, req proto.Request, w io.Writer) (int64, error) {
	m.mu.Lock()
	var sess *yamux.Session
	if l := m.live[in.ID]; l != nil {
		sess = l.sess
	}
	m.mu.Unlock()
	if sess == nil {
		return 0, errors.New(in.Name + " is offline")
	}
	stream, err := sess.Open()
	if err != nil {
		return 0, err
	}
	defer stream.Close()
	_ = stream.SetDeadline(time.Now().Add(copyWait))
	if err := proto.Write(stream, req); err != nil {
		return 0, err
	}
	var resp proto.Response
	if err := proto.Read(stream, &resp); err != nil {
		return 0, err
	}
	if !resp.OK {
		if resp.Error == "operation not allowed" {
			return 0, errors.New("update the HassFleet Connector on " + in.Name + " to 0.9.0 to keep copies of its backups")
		}
		if strings.HasPrefix(resp.Error, "copying backups is switched off") {
			return 0, errors.New("copying backups is switched off on " + in.Name + ": turn on Allow backup copies in the HassFleet Connector's configuration there")
		}
		return 0, errors.New(resp.Error)
	}
	return io.Copy(w, stream)
}

func copyNote(copy bool) string {
	if copy {
		return ", with a copy in HassFleet"
	}
	return ""
}

// sizeText says how big a file is: "2.1 GB", "340 MB".
func sizeText(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f kB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d bytes", n)
}

// autoCopy copies the newest backup of an instance that keeps copies, once.
// Call with m.mu held; it starts the copy in the background.
func (m *Manager) autoCopy(in Instance, l *live) {
	if !in.CopyBackups || l.status == nil || l.copying != "" || !l.backupAt.IsZero() || l.status.Backup.Busy {
		return
	}
	var newest *ha.BackupEntry
	for i := range l.status.Backup.Backups {
		if b := l.status.Backup.Backups[i]; b.Agent != "" {
			newest = &l.status.Backup.Backups[i]
			break
		}
	}
	if newest == nil || m.hasCopy(in.ID, newest.ID) || time.Since(l.copyFailed[newest.ID]) < copyRetry {
		return
	}
	b := *newest
	// Not one that would be removed right away, because newer copies are kept
	// of backups that are no longer on the instance.
	list := append([]Copy{{ID: b.ID, Date: b.Date}}, m.copies[in.ID]...)
	sortCopies(list)
	if _, drop := splitCopies(list, m.keepCopies()); slices.ContainsFunc(drop, func(c Copy) bool { return c.ID == b.ID }) {
		return
	}
	l.copying = b.ID
	go func() {
		err := m.copyBackup(in, b)
		m.mu.Lock()
		l := m.getLive(in.ID)
		l.copying = ""
		first := false
		if err != nil {
			if l.copyFailed == nil {
				l.copyFailed = map[string]time.Time{}
			}
			_, tried := l.copyFailed[b.ID]
			first = !tried
			l.copyFailed[b.ID] = time.Now()
		}
		m.mu.Unlock()
		if first {
			m.addEvent(Event{Level: "error", Instance: in.Name, InstID: in.ID, Kind: kindBackup, Text: "Backup copy failed: " + err.Error()})
		}
	}()
}

func backupLabel(b ha.BackupEntry) string {
	if b.Name != "" {
		return b.Name
	}
	return b.Date.Format("2 Jan 2006 15:04")
}

// canBackup says why an instance cannot make a backup now, or "".
// Call with m.mu held.
func canBackup(in Instance, l *live, kind string) string {
	if !ha.ValidBackup(kind) {
		return "unknown kind of backup"
	}
	online := l.sess != nil
	if in.Mode == "direct" {
		online = !l.lastOK.IsZero() && l.lastError == ""
	}
	switch {
	case !online || l.status == nil:
		return in.Name + " is offline"
	case !l.status.Backup.Available:
		return in.Name + " cannot make backups from HassFleet (Home Assistant 2025.1 or newer is needed)"
	case !l.backupAt.IsZero() || l.backupQueued || l.status.Backup.Busy:
		return in.Name + " is already making a backup"
	case !l.restartAt.IsZero() || l.restartQueued:
		return in.Name + " is restarting"
	case !l.updating.IsZero():
		return in.Name + " is updating"
	}
	return ""
}

// runBackup makes a backup and, when asked, copies it into HassFleet. It
// reports whether the backup was made.
func (m *Manager) runBackup(in Instance, kind string, copyIt bool) bool {
	m.mu.Lock()
	l := m.getLive(in.ID)
	l.backupQueued = false
	if why := canBackup(in, l, kind); why != "" {
		l.backupKind = ""
		m.mu.Unlock()
		m.addEvent(Event{Level: "error", Instance: in.Name, InstID: in.ID, Kind: kindBackup, Text: "Backup not made: " + why})
		return false
	}
	start := time.Now().UTC()
	l.backupKind, l.backupAt, l.backupCopy = kind, start, copyIt
	m.mu.Unlock()

	var b *ha.BackupEntry
	var err error
	if in.Mode == "direct" {
		var c *ha.Client
		if c, err = m.directClient(in); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), backupWait)
			b, err = c.Backup(ctx, kind)
			cancel()
		}
	} else {
		var resp *proto.Response
		resp, err = m.call(in.ID, proto.Request{Op: proto.OpBackup, BackupKind: kind}, backupWait)
		switch {
		case resp != nil && resp.Error == "operation not allowed":
			err = errors.New("update the HassFleet Connector on " + in.Name + " to 0.9.0 to make backups from here")
		case err == nil && resp.Backup == nil:
			err = errors.New("the connector did not say which backup it made")
		case err == nil:
			b = resp.Backup
		}
	}
	if err != nil {
		m.mu.Lock()
		l.backupKind, l.backupAt, l.backupCopy = "", time.Time{}, false
		m.mu.Unlock()
		m.addEvent(Event{Level: "error", Instance: in.Name, InstID: in.ID, Kind: kindBackup, Text: "Backup not made: " + err.Error()})
		return false
	}
	m.addEvent(Event{Level: "info", Instance: in.Name, InstID: in.ID,
		Text: fmt.Sprintf("Backup made in %s: %s (%s)", shortDuration(time.Since(start)), backupLabel(*b), sizeText(b.Size))})
	if copyIt {
		m.mu.Lock()
		l.copying = b.ID
		m.mu.Unlock()
		if err := m.copyBackup(in, *b); err != nil {
			m.addEvent(Event{Level: "error", Instance: in.Name, InstID: in.ID, Kind: kindBackup, Text: "Backup copy failed: " + err.Error()})
		}
		m.mu.Lock()
		l.copying = ""
		m.mu.Unlock()
	}
	m.mu.Lock()
	l.backupKind, l.backupAt, l.backupCopy = "", time.Time{}, false
	m.mu.Unlock()
	m.refresh(in.ID)
	return true
}

func (m *Manager) apiBackup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind string `json:"kind"`
		Copy bool   `json:"copy"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	in, _, ok := m.need(w, r, lvlUpdate)
	if !ok {
		return
	}
	m.mu.Lock()
	l := m.getLive(in.ID)
	why := canBackup(in, l, req.Kind)
	if why == "" {
		// Marked now, so a second click is refused; runBackup takes over.
		l.backupQueued, l.backupKind, l.backupCopy = true, req.Kind, req.Copy
	}
	m.mu.Unlock()
	if why != "" {
		writeErr(w, http.StatusBadRequest, why)
		return
	}
	m.audit(r, "info", in.Name, backupWhat[req.Kind]+copyNote(req.Copy))
	go m.runBackup(in, req.Kind, req.Copy)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// apiBackupMany makes backups on several instances one after another. A
// failure is reported and the next one still goes ahead.
func (m *Manager) apiBackupMany(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind string   `json:"kind"`
		Copy bool     `json:"copy"`
		IDs  []string `json:"ids"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.IDs) == 0 || len(req.IDs) > 200 {
		writeErr(w, http.StatusBadRequest, "choose the instances to back up")
		return
	}
	var list []Instance
	seen := map[string]bool{}
	for _, id := range req.IDs {
		in, _, found := m.findInstance(id)
		if !found || m.levelOf(r, id) < lvlUpdate {
			writeErr(w, http.StatusForbidden, "you may not back up one of these instances")
			return
		}
		if !seen[id] {
			seen[id] = true
			list = append(list, in)
		}
	}
	m.mu.Lock()
	for _, in := range list {
		if why := canBackup(in, m.getLive(in.ID), req.Kind); why != "" {
			m.mu.Unlock()
			writeErr(w, http.StatusBadRequest, why)
			return
		}
	}
	for _, in := range list {
		l := m.getLive(in.ID)
		l.backupQueued, l.backupKind, l.backupCopy = true, req.Kind, req.Copy
	}
	m.mu.Unlock()
	for _, in := range list {
		m.audit(r, "info", in.Name, backupWhat[req.Kind]+copyNote(req.Copy)+" (one by one with other instances)")
	}
	go func() {
		var failed []string
		for _, in := range list {
			if !m.runBackup(in, req.Kind, req.Copy) {
				failed = append(failed, in.Name)
			}
		}
		if len(failed) > 0 && len(list) > 1 {
			m.addEvent(Event{Level: "warning", Kind: kindBackup, Text: fmt.Sprintf("Backed up %d of %d instances. No backup on %s", len(list)-len(failed), len(list), joinNames(failed))})
		}
	}()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// apiCopyBackups switches keeping copies of new backups on or off.
func (m *Manager) apiCopyBackups(w http.ResponseWriter, r *http.Request) {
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
	_ = m.store.Update(func(d *Data) error {
		if p := d.instance(in.ID); p != nil {
			p.CopyBackups = req.On
			in = *p
		}
		return nil
	})
	if req.On {
		m.audit(r, "info", in.Name, "Backup copies switched on")
		m.mu.Lock()
		m.autoCopy(in, m.getLive(in.ID))
		m.mu.Unlock()
	} else {
		m.audit(r, "info", in.Name, "Backup copies switched off")
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// apiDownloadCopy sends a copy to the browser.
func (m *Manager) apiDownloadCopy(w http.ResponseWriter, r *http.Request) {
	in, _, ok := m.need(w, r, lvlManage)
	if !ok {
		return
	}
	bid := r.PathValue("backup")
	var c *Copy
	for _, x := range m.copiesOf(in.ID) {
		if x.ID == bid {
			c = &x
			break
		}
	}
	if c == nil {
		writeErr(w, http.StatusNotFound, "this copy no longer exists")
		return
	}
	f, err := os.Open(filepath.Join(m.copyDir(in.ID), c.ID+".tar"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "this copy no longer exists")
		return
	}
	defer f.Close()
	m.audit(r, "info", in.Name, "Backup copy downloaded: "+c.Date.Format("2 Jan 2006 15:04"))
	name := fmt.Sprintf("%s_%s_%s.tar", fileSafe(in.Name), c.Date.Format("2006-01-02_1504"), c.ID)
	w.Header().Set("Content-Type", "application/x-tar")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	http.ServeContent(w, r, name, c.CopiedAt, f)
}

func fileSafe(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "instance"
	}
	return b.String()
}

// apiLogs returns the whole system log of an instance.
func (m *Manager) apiLogs(w http.ResponseWriter, r *http.Request) {
	in, _, ok := m.need(w, r, lvlView)
	if !ok {
		return
	}
	var logs []ha.LogEntry
	var err error
	if in.Mode == "direct" {
		var c *ha.Client
		if c, err = m.directClient(in); err == nil {
			ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
			logs, err = c.Logs(ctx)
			cancel()
		}
	} else {
		var resp *proto.Response
		resp, err = m.call(in.ID, proto.Request{Op: proto.OpLogs}, 40*time.Second)
		switch {
		case resp != nil && resp.Error == "operation not allowed":
			err = errors.New("update the HassFleet Connector on " + in.Name + " to 0.9.0 to read its log here")
		case err == nil:
			logs = resp.Logs
		}
	}
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	if logs == nil {
		logs = []ha.LogEntry{}
	}
	writeJSON(w, http.StatusOK, logs)
}
