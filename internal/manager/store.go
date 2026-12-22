package manager

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/BlameTheDNS/HassFleet/internal/enroll"
)

// Instance is one Home Assistant the manager looks after.
type Instance struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Mode        string    `json:"mode"` // app, docker, direct
	Created     time.Time `json:"created"`
	Enrolled    bool      `json:"enrolled"`
	TokenHash   string    `json:"token_hash,omitempty"`
	CodeHash    string    `json:"code_hash,omitempty"`
	CodeExpires time.Time `json:"code_expires,omitempty"`
	URL         string    `json:"url,omitempty"`       // direct mode
	EncToken    string    `json:"enc_token,omitempty"` // direct mode, AES-GCM
	Group       string    `json:"group,omitempty"`     // Group.ID
	// OpenURL is the address people use to open this Home Assistant, set
	// by hand when HassFleet cannot tell.
	OpenURL string `json:"open_url,omitempty"`
	// CopyBackups keeps a copy of each new backup in HassFleet.
	CopyBackups bool `json:"copy_backups,omitempty"`
	// Opening Home Assistant through HassFleet, see open.go: whether it is
	// on and since when, and the first part of the instance's address there.
	OpenOn    bool       `json:"open_on,omitempty"`
	OpenSince *time.Time `json:"open_since,omitempty"`
	OpenName  string     `json:"open_name,omitempty"`
}

// Data is everything persisted in hassfleet.json.
type Data struct {
	SetupDone     bool            `json:"setup_done"`
	SetupStep     int             `json:"setup_step"`
	AdminUser     string          `json:"admin_user,omitempty"` // before 0.2.0
	AdminHash     string          `json:"admin_hash,omitempty"` // before 0.2.0
	Users         []*User         `json:"users,omitempty"`
	PublicAddress string          `json:"public_address,omitempty"`
	PollSeconds   int             `json:"poll_seconds"`
	BackupDays    int             `json:"backup_days"`
	KeepCopies    int             `json:"keep_copies"`
	TimeZone      string          `json:"time_zone,omitempty"`      // of the weekly summary and the days in the history
	OpenDomain    string          `json:"open_domain,omitempty"`    // instances open at <name>.<this>
	SelfBackupAt  *time.Time      `json:"self_backup_at,omitempty"` // when HassFleet's own backup was last downloaded
	Notify        *NotifySettings `json:"notify,omitempty"`
	Instances     []*Instance     `json:"instances"`
	Groups        []*Group        `json:"groups,omitempty"`
	Invites       []*Invite       `json:"invites,omitempty"`
}

// Store guards Data and writes it atomically.
type Store struct {
	mu   sync.Mutex
	path string
	d    Data
	gcm  atomic.Pointer[cipher.AEAD] // seals tokens; replaced by a restore
}

func openStore(dir string) (*Store, error) {
	s := &Store{path: filepath.Join(dir, "hassfleet.json")}
	if raw, err := os.ReadFile(s.path); err == nil {
		if err := json.Unmarshal(raw, &s.d); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	s.d.normalize()
	key, err := loadOrCreateFile(filepath.Join(dir, "secret.key"), func() ([]byte, error) {
		k := make([]byte, 32)
		_, err := rand.Read(k)
		return k, err
	})
	if err != nil {
		return nil, err
	}
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	s.gcm.Store(&gcm)
	return s, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// normalize fills in defaults and moves data from older versions.
func (d *Data) normalize() {
	if d.PollSeconds == 0 {
		d.PollSeconds = 120
	}
	if d.BackupDays == 0 {
		d.BackupDays = 7
	}
	if d.KeepCopies == 0 {
		d.KeepCopies = 3
	}
	// 0.2.0 moved the single admin into the user list; it sets up
	// two-factor sign-in at its next login.
	if d.AdminHash != "" && len(d.Users) == 0 {
		d.Users = []*User{newUser(d.AdminUser, d.AdminHash, "admin")}
		d.AdminUser, d.AdminHash = "", ""
	}
}

// replace puts restored data in the place of a store without accounts.
// before runs first, with the store locked.
func (s *Store) replace(d Data, key []byte, before func() error) error {
	gcm, err := newGCM(key)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.d.Users) > 0 {
		return errors.New("an account already exists; log in instead")
	}
	if err := before(); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(&d, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFile(s.path, raw); err != nil {
		return err
	}
	s.d = d
	s.gcm.Store(&gcm)
	return nil
}

// View runs fn with the data locked, read only.
func (s *Store) View(fn func(d *Data)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.d)
}

// Update runs fn with the data locked and saves when fn returns nil.
func (s *Store) Update(fn func(d *Data) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(&s.d); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(&s.d, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(s.path, raw)
}

func (d *Data) instance(id string) *Instance {
	for _, in := range d.Instances {
		if in.ID == id {
			return in
		}
	}
	return nil
}

func (s *Store) seal(plain string) string {
	gcm := *s.gcm.Load()
	nonce := make([]byte, gcm.NonceSize())
	_, _ = rand.Read(nonce)
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(plain), nil))
}

func (s *Store) open(sealed string) (string, error) {
	gcm := *s.gcm.Load()
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil || len(raw) < gcm.NonceSize() {
		return "", errors.New("stored token is damaged")
	}
	n := gcm.NonceSize()
	out, err := gcm.Open(nil, raw[:n], raw[n:], nil)
	return string(out), err
}

func randomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashToken(t string) string {
	sum := sha256.Sum256([]byte(t))
	return hex.EncodeToString(sum[:])
}

func loadOrCreateFile(path string, gen func() ([]byte, error)) ([]byte, error) {
	if b, err := os.ReadFile(path); err == nil {
		return b, nil
	}
	b, err := gen()
	if err != nil {
		return nil, err
	}
	return b, os.WriteFile(path, b, 0o600)
}

// loadOrCreateCert returns the control port certificate and its fingerprint.
// The certificate is self-signed; connectors pin its fingerprint.
func loadOrCreateCert(dir string) (tls.Certificate, string, error) {
	certPath, keyPath := filepath.Join(dir, "control-cert.pem"), filepath.Join(dir, "control-key.pem")
	if c, err := tls.LoadX509KeyPair(certPath, keyPath); err == nil && len(c.Certificate) > 0 {
		return c, enroll.Fingerprint(c.Certificate[0]), nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "HassFleet manager"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(30, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"hassfleet"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	kder, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		return tls.Certificate{}, "", err
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kder}), 0o600); err != nil {
		return tls.Certificate{}, "", err
	}
	c, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	return c, enroll.Fingerprint(der), nil
}
