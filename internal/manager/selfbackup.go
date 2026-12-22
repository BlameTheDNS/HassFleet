package manager

// HassFleet's own backup: everything a new HassFleet needs to take over,
// except the copies of Home Assistant backups. It holds the control port's
// private key and the key of the stored tokens, so the file is always
// encrypted with a password the person chooses.
//
// The file is: a line that names the format, 16 bytes salt, 12 bytes nonce,
// and gzipped JSON (selfBackup) sealed with AES-256-GCM. The key comes from
// the password with Argon2id. The first line and the salt are authenticated.

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/BlameTheDNS/HassFleet/internal/enroll"
)

const (
	selfBackupMagic = "HassFleet backup 1\n"
	selfBackupSalt  = 16
	maxSelfBackup   = 64 << 20  // the file
	maxSelfUnpacked = 256 << 20 // its content
)

// Files of the data folder, by the name they have there.
const (
	fileData    = "hassfleet.json"
	fileKey     = "secret.key"
	fileCert    = "control-cert.pem"
	fileCertK   = "control-key.pem"
	fileEvents  = "events.json"
	fileHistory = "history.json"
)

// selfBackup is the content of the file.
type selfBackup struct {
	Version string            `json:"version"` // of the HassFleet that made it
	Created time.Time         `json:"created"`
	Files   map[string][]byte `json:"files"`
}

func selfBackupKey(password string, salt []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(argon2.IDKey([]byte(password), salt, 3, 64<<10, 4, 32))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// seal encrypts the backup with a password.
func (b *selfBackup) seal(password string) ([]byte, error) {
	raw, err := json.Marshal(b)
	if err != nil {
		return nil, err
	}
	var zipped bytes.Buffer
	w := gzip.NewWriter(&zipped)
	_, _ = w.Write(raw)
	if err := w.Close(); err != nil {
		return nil, err
	}
	random := make([]byte, selfBackupSalt+12)
	if _, err := rand.Read(random); err != nil {
		return nil, err
	}
	gcm, err := selfBackupKey(password, random[:selfBackupSalt])
	if err != nil {
		return nil, err
	}
	out := append([]byte(selfBackupMagic), random...)
	head := len(selfBackupMagic) + selfBackupSalt
	return gcm.Seal(out, out[head:], zipped.Bytes(), bytes.Clone(out[:head])), nil
}

// openSelfBackup decrypts a backup file.
func openSelfBackup(file []byte, password string) (*selfBackup, error) {
	rest, ok := bytes.CutPrefix(file, []byte(selfBackupMagic))
	if !ok {
		if bytes.HasPrefix(file, []byte("HassFleet backup ")) {
			return nil, errors.New("this backup was made by a newer HassFleet; update this one first")
		}
		return nil, errors.New("this is not a HassFleet backup; choose the file you downloaded under Settings › Backups")
	}
	if len(rest) < selfBackupSalt+12+16 {
		return nil, errors.New("this backup is not complete")
	}
	gcm, err := selfBackupKey(password, rest[:selfBackupSalt])
	if err != nil {
		return nil, err
	}
	head := len(selfBackupMagic) + selfBackupSalt
	zipped, err := gcm.Open(nil, file[head:head+12], file[head+12:], file[:head])
	if err != nil {
		return nil, errors.New("the password of the backup is wrong, or the file is damaged")
	}
	z, err := gzip.NewReader(bytes.NewReader(zipped))
	if err != nil {
		return nil, errors.New("this backup is damaged")
	}
	raw, err := io.ReadAll(io.LimitReader(z, maxSelfUnpacked))
	if err != nil {
		return nil, errors.New("this backup is damaged")
	}
	b := &selfBackup{}
	if json.Unmarshal(raw, b) != nil {
		return nil, errors.New("this backup is damaged")
	}
	return b, nil
}

// makeSelfBackup collects the files. The settings come from memory and the
// rest from disk, where it is always up to date.
func (m *Manager) makeSelfBackup() (*selfBackup, error) {
	b := &selfBackup{Version: m.cfg.Version, Created: time.Now().UTC(), Files: map[string][]byte{}}
	var err error
	m.store.View(func(d *Data) { b.Files[fileData], err = json.MarshalIndent(d, "", "  ") })
	if err != nil {
		return nil, err
	}
	for _, name := range []string{fileKey, fileCert, fileCertK} {
		if b.Files[name], err = os.ReadFile(filepath.Join(m.cfg.DataDir, name)); err != nil {
			return nil, err
		}
	}
	m.mu.Lock()
	b.Files[fileEvents], _ = json.Marshal(m.events)
	m.mu.Unlock()
	b.Files[fileHistory] = m.history.dump()
	return b, nil
}

// apiSelfBackup sends HassFleet's own backup, encrypted with the password in
// the request.
func (m *Manager) apiSelfBackup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BackupPassword string `json:"backup_password"`
		Password       string `json:"password"`
		Code           string `json:"code"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.BackupPassword) < 10 || len(req.BackupPassword) > 200 {
		writeErr(w, http.StatusBadRequest, "use a password of at least 10 characters for the backup")
		return
	}
	if err := m.stepUp(r, req.Password, req.Code); err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	now := time.Now().UTC()
	_ = m.store.Update(func(d *Data) error { d.SelfBackupAt = &now; return nil })
	b, err := m.makeSelfBackup()
	var file []byte
	if err == nil {
		file, err = b.seal(req.BackupPassword)
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "the backup could not be made: "+plainPathErr(err))
		return
	}
	m.audit(r, "info", "", "HassFleet's own backup downloaded")
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+selfBackupName(now)+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(file)))
	_, _ = w.Write(file)
}

func selfBackupName(t time.Time) string {
	return "hassfleet_" + t.Local().Format("2006-01-02_1504") + ".hfbackup"
}

// apiSetupRestore turns a HassFleet that has no account yet into the one the
// backup was made of.
func (m *Manager) apiSetupRestore(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-HassFleet") != "1" {
		writeErr(w, http.StatusForbidden, "missing request header")
		return
	}
	ip := clientIP(r)
	if m.tooManyAttempts(ip, "") {
		writeErr(w, http.StatusTooManyRequests, "too many attempts; wait a few minutes")
		return
	}
	// The code comes in a header, so nothing is read from someone who does
	// not have it.
	if m.setupCode == "" || subtle.ConstantTimeCompare([]byte(normCode(r.Header.Get("X-Setup-Code"))), []byte(normCode(m.setupCode))) != 1 {
		m.sessions.fail(lockKeysIP(ip))
		writeErr(w, http.StatusUnauthorized, "the setup code is not right; find it in the HassFleet log")
		return
	}
	var req struct {
		Password string `json:"password"`
		File     []byte `json:"file"` // base64
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSelfBackup*4/3+4096)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "the backup could not be read")
		return
	}
	b, err := openSelfBackup(req.File, req.Password)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if newerVersion(b.Version, m.cfg.Version) {
		writeErr(w, http.StatusBadRequest, "this backup was made by HassFleet "+b.Version+"; update this one ("+m.cfg.Version+") first")
		return
	}
	if err := m.restore(b); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	m.setupCode = ""
	m.addEvent(Event{Level: "info", Text: "HassFleet restored from its own backup of " + b.Created.Local().Format("2 Jan 2006 15:04"), IP: ip, Kind: kindSecurity})
	out := map[string]any{"created": b.Created}
	var ids []string
	m.store.View(func(d *Data) {
		connectors := 0
		for _, in := range d.Instances {
			ids = append(ids, in.ID)
			if in.Mode != "direct" {
				connectors++
			}
		}
		out["instances"], out["connectors"], out["people"], out["public_address"] = len(d.Instances), connectors, len(d.Users), d.PublicAddress
	})
	for _, id := range ids {
		go m.refresh(id)
	}
	writeJSON(w, http.StatusOK, out)
}

// restore checks a backup, writes its files and takes them into use.
func (m *Manager) restore(b *selfBackup) error {
	damaged := errors.New("this backup is not complete")
	var d Data
	if json.Unmarshal(b.Files[fileData], &d) != nil || len(b.Files[fileKey]) != 32 {
		return damaged
	}
	d.normalize()
	if len(d.Users) == 0 {
		return errors.New("this backup holds no account to log in with")
	}
	cert, err := tls.X509KeyPair(b.Files[fileCert], b.Files[fileCertK])
	if err != nil || len(cert.Certificate) == 0 {
		return damaged
	}
	var events []Event
	_ = json.Unmarshal(b.Files[fileEvents], &events)

	// The settings are written last: until then a restart finds a HassFleet
	// that is not set up, and the restore can be done again.
	err = m.store.replace(d, b.Files[fileKey], func() error {
		for _, name := range []string{fileKey, fileCert, fileCertK, fileEvents, fileHistory} {
			if raw, ok := b.Files[name]; ok {
				if err := writeFile(filepath.Join(m.cfg.DataDir, name), raw); err != nil {
					return fmt.Errorf("HassFleet cannot write to its data folder: %s", plainPathErr(err))
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	m.identity.Store(&identity{cert, enroll.Fingerprint(cert.Certificate[0])})
	m.mu.Lock()
	m.events = events
	m.mu.Unlock()
	m.history.load(b.Files[fileHistory])
	return nil
}

// writeFile writes a file so that it is never half written.
func writeFile(path string, raw []byte) error {
	if err := os.WriteFile(path+".tmp", raw, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// newerVersion tells whether version a is newer than b. Development builds
// have no number and are never newer or older.
func newerVersion(a, b string) bool {
	x, okA := versionParts(a)
	y, okB := versionParts(b)
	if !okA || !okB {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func versionParts(v string) (out [3]int, ok bool) {
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
