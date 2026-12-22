package manager

// Checking the copies of backups that HassFleet keeps.
//
// A new copy is read from start to end: the archive must be whole, its
// backup.json readable, and everything backup.json lists must be there and
// complete. Parts that are not encrypted are unpacked in memory, which
// checks their checksum. Encrypted parts cannot be opened without the
// instance's backup key, but their header says how long they must be.
//
// The SHA-256 of the file is stored with the copy. Each copy is read again
// every week and compared with it, so a failing disk is noticed.

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// recheckEvery is how often a stored copy is read again.
const recheckEvery = 7 * 24 * time.Hour

const changedOnDisk = "the file changed on the disk of HassFleet"

// maxBackupJSON is more than any real backup.json.
const maxBackupJSON = 8 << 20

// backupIndex is the part of backup.json that says what a backup holds.
type backupIndex struct {
	HomeAssistant *struct {
		Version *string `json:"version"`
	} `json:"homeassistant"`
	Addons []struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
	} `json:"addons"`
	Folders []string `json:"folders"`
}

type backupPart struct {
	slugs []string // the names its archive can have
	name  string
}

// parts lists what must be in the archive.
func (x *backupIndex) parts() []backupPart {
	var out []backupPart
	if x.HomeAssistant != nil && x.HomeAssistant.Version != nil {
		out = append(out, backupPart{[]string{"homeassistant"}, "Home Assistant"})
	}
	for _, a := range x.Addons {
		if a.Slug != "" {
			out = append(out, backupPart{[]string{a.Slug}, partName(a.Slug, a.Name)})
		}
	}
	for _, f := range x.Folders {
		switch f {
		case "homeassistant", "":
		case "addons/local", "apps/local":
			// Renamed in 2026; either name can be in the archive.
			out = append(out, backupPart{[]string{"addons_local", "apps_local"}, partName(f, "")})
		default:
			out = append(out, backupPart{[]string{strings.ReplaceAll(f, "/", "_")}, partName(f, "")})
		}
	}
	return out
}

func partName(slug, name string) string {
	switch {
	case name != "":
		return name
	case slug == "homeassistant":
		return "Home Assistant"
	case slug == "supervisor":
		return "the Supervisor settings"
	case slug == "share", slug == "media", slug == "ssl":
		return "the " + slug + " folder"
	case strings.HasPrefix(slug, "addons"), strings.HasPrefix(slug, "apps"):
		return "the folder with local apps"
	}
	return slug
}

// damage is a reason a copy cannot be used, in words that follow "Damaged: ".
type damage string

func (d damage) Error() string { return string(d) }

// readErr is an error of the disk, as opposed to a damaged backup.
type readErr struct{ error }

func (e readErr) Unwrap() error { return e.error }

// trackReader remembers a read error of the file itself, so it can be told
// apart from an archive that makes no sense.
type trackReader struct {
	r   io.Reader
	err error
}

func (t *trackReader) Read(p []byte) (int, error) {
	n, err := t.r.Read(p)
	if err != nil && err != io.EOF {
		t.err = err
	}
	return n, err
}

// checkBackupFile reads a whole backup and returns its SHA-256. The error is
// a damage when the backup cannot be used, or a readErr when the file could
// not be read at all.
func checkBackupFile(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", readErr{err}
	}
	defer f.Close()
	h := sha256.New()
	src := &trackReader{r: f}
	all := io.TeeReader(bufio.NewReaderSize(src, 1<<20), h)
	bad := checkBackup(all)
	// The rest of the file counts for the checksum as well.
	if _, err := io.Copy(io.Discard, all); err != nil && src.err == nil {
		src.err = err
	}
	if src.err != nil {
		return "", readErr{src.err}
	}
	return hex.EncodeToString(h.Sum(nil)), bad
}

// hashFile returns the SHA-256 of a file.
func hashFile(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", readErr{err}
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", readErr{err}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// checkBackup reads a backup archive and returns what is wrong with it.
func checkBackup(r io.Reader) error {
	tr := tar.NewReader(r)
	var index *backupIndex
	found := map[string]error{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			if len(found) == 0 && index == nil && !errors.Is(err, io.ErrUnexpectedEOF) {
				return damage("it is not a Home Assistant backup")
			}
			return damage("the file is cut off or unreadable")
		}
		name := path.Clean(h.Name)
		if name == "backup.json" {
			raw, err := io.ReadAll(io.LimitReader(tr, maxBackupJSON))
			if err != nil {
				return damage("the file is cut off or unreadable")
			}
			index = &backupIndex{}
			if json.Unmarshal(raw, index) != nil {
				return damage("its list of contents (backup.json) is unreadable")
			}
			continue
		}
		slug, ext, _ := strings.Cut(name, ".")
		if h.Typeflag != tar.TypeReg || strings.Contains(name, "/") || (ext != "tar" && ext != "tar.gz" && ext != "tgz") {
			continue
		}
		found[slug] = checkPart(tr, h.Size)
	}
	if index == nil {
		return damage("its list of contents (backup.json) is missing")
	}
	names := map[string]string{}
	var missing []string
	for _, p := range index.parts() {
		ok := false
		for _, s := range p.slugs {
			names[s] = p.name
			_, has := found[s]
			ok = ok || has
		}
		if !ok {
			missing = append(missing, p.name)
		}
	}
	if len(missing) > 0 {
		verb := " is"
		if len(missing) > 1 {
			verb = " are"
		}
		return damage(joinNames(missing) + verb + " missing from it")
	}
	for _, slug := range slices.Sorted(maps.Keys(found)) {
		if err := found[slug]; err != nil {
			name := names[slug]
			if name == "" {
				name = partName(slug, "")
			}
			return damage(name + " " + err.Error())
		}
	}
	return nil
}

// Header lengths and overhead of SecureTar, the encryption of Home
// Assistant's backups (github.com/home-assistant-libs/securetar).
const (
	secureTarMagic  = "SecureTar"
	secureTarV2Head = 16 + 16 + 16
	secureTarV3Head = 16 + 16 + 104
	secureTarChunk  = 1 << 20
	secureTarABytes = 17
)

// checkPart reads one part of a backup. The error follows the part's name.
func checkPart(r io.Reader, size int64) error {
	if size == 0 {
		return errors.New("is empty")
	}
	br := bufio.NewReaderSize(r, 64<<10)
	head, _ := br.Peek(32)
	switch {
	case len(head) == 32 && string(head[:9]) == secureTarMagic:
		plain := int64(binary.BigEndian.Uint64(head[16:24]))
		var want int64
		switch head[9] {
		case 2:
			want = secureTarV2Head + plain + 16 - plain%16
		case 3:
			chunks := max((plain+secureTarChunk-1)/secureTarChunk, 1)
			want = secureTarV3Head + plain + chunks*secureTarABytes
		default:
			return nil // newer than this HassFleet knows
		}
		if plain < 0 || size < want {
			return errors.New("is not complete")
		}
	case len(head) > 2 && head[0] == 0x1f && head[1] == 0x8b:
		if !gzipWhole(br) {
			return errors.New("is damaged")
		}
	}
	// Anything else is a part that is not compressed, or encrypted the way
	// it was before 2025, without a header to check.
	return nil
}

// gzipWhole unpacks a gzip file and checks its checksums. Padding after the
// last one is fine.
func gzipWhole(br *bufio.Reader) bool {
	gz, err := gzip.NewReader(br)
	if err != nil {
		return false
	}
	for {
		gz.Multistream(false)
		if _, err := io.Copy(io.Discard, gz); err != nil {
			return false
		}
		switch err := gz.Reset(br); err {
		case nil:
		case io.EOF, gzip.ErrHeader:
			return true
		default:
			return errors.Is(err, io.ErrUnexpectedEOF)
		}
	}
}

// checkCopies checks the copies that were not checked for a week, one at a
// time. Copies from before 0.10.0 get their first check here.
func (m *Manager) checkCopies() {
	type job struct {
		inst string
		c    Copy
	}
	var due []job
	m.mu.Lock()
	for id, list := range m.copies {
		for _, c := range list {
			if time.Since(c.CheckedAt) >= recheckEvery {
				due = append(due, job{id, c})
			}
		}
	}
	m.mu.Unlock()
	for _, j := range due {
		m.recheck(j.inst, j.c)
	}
}

// recheck reads one copy again and stores the result.
func (m *Manager) recheck(inst string, c Copy) {
	file := filepath.Join(m.copyDir(inst), c.ID+".tar")
	was := c.Problem
	if c.SHA256 == "" || was != "" {
		// Never checked, or damaged: look at the content (again).
		sum, problem := copyProblem(checkBackupFile(file))
		if c.SHA256 == "" {
			c.SHA256 = sum
		} else if sum != "" && sum != c.SHA256 {
			problem = changedOnDisk
		}
		c.Problem = problem
	} else if sum, err := hashFile(file); err != nil {
		_, c.Problem = copyProblem("", err)
	} else if sum != c.SHA256 {
		c.Problem = changedOnDisk
	}
	c.CheckedAt = time.Now().UTC()
	if !m.saveCheck(inst, c) || c.Problem == "" || c.Problem == was {
		return
	}
	in, _, _ := m.findInstance(inst)
	m.addEvent(Event{Level: "error", Instance: in.Name, InstID: inst, Kind: kindBackup, Text: damagedText(c)})
}

// saveCheck stores the result of a check. It reports false when the copy was
// removed in the meantime.
func (m *Manager) saveCheck(inst string, c Copy) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.copies[inst] {
		if x := &m.copies[inst][i]; x.ID == c.ID && x.CopiedAt.Equal(c.CopiedAt) {
			x.SHA256, x.CheckedAt, x.Problem = c.SHA256, c.CheckedAt, c.Problem
			raw, _ := json.MarshalIndent(x, "", "  ")
			_ = os.WriteFile(filepath.Join(m.copyDir(inst), c.ID+".json"), raw, 0o600)
			return true
		}
	}
	return false
}

// copyProblem turns the outcome of a check into what is stored.
func copyProblem(sum string, err error) (string, string) {
	var d damage
	switch {
	case err == nil:
		return sum, ""
	case errors.As(err, &d):
		return sum, string(d)
	}
	return "", "HassFleet cannot read the file: " + plainPathErr(err)
}

// plainPathErr leaves the path out of a file error.
func plainPathErr(err error) string {
	var pe *os.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

func damagedText(c Copy) string {
	return fmt.Sprintf("Backup copy damaged (%s): %s", c.Date.Format("2 Jan 2006 15:04"), c.Problem)
}

func (m *Manager) checkCopiesLoop() {
	for {
		m.checkCopies()
		time.Sleep(time.Hour)
	}
}
