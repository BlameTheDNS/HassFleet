// Package hatest is a fake Home Assistant for tests: REST states, update
// installs and the websocket commands HassFleet uses.
package hatest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// Token is the access token the fake accepts.
const Token = "test-token"

// UserToken belongs to a user who is not an administrator: Home Assistant
// refuses the admin-only commands, such as the system log.
const UserToken = "user-token"

// Fake is a fake Home Assistant handler.
type Fake struct {
	http.Handler
	mu        sync.Mutex
	installed []map[string]any
	notified  []map[string]any
	checks    []string
	skipped   map[string]bool
	restarts  []string
	downUntil time.Time
	downtime  time.Duration
	badConfig bool
	backups   []fakeBackup
	backingUp time.Time // when the running backup is done; zero when none runs
	backupErr string    // makes the next backup fail with this reason
	lastFail  string
	downloads []string
	damaged   bool // downloads miss an app
	trusted   bool // trusted_networks holds the address of whoever asks
}

// SetTrusted makes the fake offer a login without a password, the way
// trusted_networks does.
func (s *Fake) SetTrusted(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trusted = on
}

// loginPage stands for Home Assistant's own web interface: it connects to the
// websocket like the real one.
const loginPage = `<!DOCTYPE html><html lang="en"><meta charset="utf-8"><title>Home Assistant</title>
<body style="font-family:sans-serif;display:grid;place-items:center;height:90vh;text-align:center"><div><h1 style="font-weight:400">Welcome home!</h1><p id="s">Connecting…</p></div>
<script>const s=document.getElementById("s"),w=new WebSocket(location.origin.replace("http","ws")+"/api/websocket");
w.onmessage=e=>s.textContent="Websocket: "+JSON.parse(e.data).type;w.onclose=()=>s.textContent="Disconnected";
navigator.serviceWorker&&navigator.serviceWorker.register("/service_worker.js").then(()=>document.title="service worker!",()=>{})</script></body></html>`

type fakeBackup struct {
	id, name, date string
	auto           bool
}

func (b fakeBackup) protected() bool { return b.id != "a" }

// BackupTime is how long a backup takes in the fake.
var BackupTime = 1500 * time.Millisecond

// FailNextBackup makes the next backup fail with reason.
func (s *Fake) FailNextBackup(reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.backupErr = reason
}

// Downloads returns the backup IDs downloaded so far.
func (s *Fake) Downloads() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.downloads...)
}

// SetDamaged makes downloaded backups miss an app.
func (s *Fake) SetDamaged(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.damaged = on
}

// BackupContent is what the fake serves for a backup: an archive like Home
// Assistant's, with Home Assistant, the app Zigbee2MQTT and the media folder.
// Backup "a" is not encrypted.
func BackupContent(id string) []byte { return backupContent(id, false) }

func backupContent(id string, damaged bool) []byte {
	protected := fakeBackup{id: id}.protected()
	index, _ := json.Marshal(map[string]any{
		"version": 2, "slug": id, "name": "Backup " + id, "date": "2026-12-09T03:00:00+00:00", "type": "partial",
		"protected": protected, "compressed": true,
		"homeassistant": map[string]any{"version": "2026.11.3", "exclude_database": false, "size": 1.2},
		"addons":        []map[string]any{{"slug": "45df7312_zigbee2mqtt", "name": "Zigbee2MQTT", "version": "2.7.0", "size": 0.1}},
		"folders":       []string{"media"},
	})
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	add := func(name string, content []byte) {
		_ = w.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(content)), Typeflag: tar.TypeReg})
		_, _ = w.Write(content)
	}
	add("./backup.json", index)
	for _, part := range []string{"supervisor", "homeassistant", "45df7312_zigbee2mqtt", "media"} {
		if damaged && part == "45df7312_zigbee2mqtt" {
			continue
		}
		var gz bytes.Buffer
		z := gzip.NewWriter(&gz)
		_, _ = z.Write(bytes.Repeat([]byte(id+" "+part+"\n"), 50))
		_ = z.Close()
		content := gz.Bytes()
		if protected {
			content = SecureTar(content)
		}
		add(part+".tar.gz", content)
	}
	_ = w.Close()
	return buf.Bytes()
}

// SecureTar wraps content the way Home Assistant's encrypted parts look
// (version 3): a header with the length, and the overhead of the encryption.
func SecureTar(content []byte) []byte {
	out := append([]byte("SecureTar\x03"), make([]byte, 6)...)
	out = binary.BigEndian.AppendUint64(out, uint64(len(content)))
	out = append(out, make([]byte, 8+104)...)
	chunks := max((len(content)+1<<20-1)>>20, 1)
	return append(append(out, content...), make([]byte, 17*chunks)...)
}

func (s *Fake) startBackup(auto bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.backingUp = time.Now().Add(BackupTime)
	n := len(s.backups) + 1
	name := "Manual backup"
	if auto {
		name = "Automatic backup 2026.11.3"
	}
	s.backups = append(s.backups, fakeBackup{id: fmt.Sprintf("new%d", n), name: name, auto: auto})
}

// backupState settles a finished backup and returns the manager state.
func (s *Fake) backupState() (state string, list []fakeBackup, failed string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.backingUp.IsZero() && time.Now().After(s.backingUp) {
		s.backingUp = time.Time{}
		last := &s.backups[len(s.backups)-1]
		if s.backupErr != "" {
			s.lastFail, s.backupErr = s.backupErr, ""
			s.backups = s.backups[:len(s.backups)-1]
		} else {
			last.date = time.Now().UTC().Format(time.RFC3339Nano)
			s.lastFail = ""
		}
	}
	state = "idle"
	list = s.backups
	if !s.backingUp.IsZero() {
		state = "create_backup"
		list = s.backups[:len(s.backups)-1]
	}
	return state, append([]fakeBackup(nil), list...), s.lastFail
}

// SetDowntime sets how long the fake is unreachable after a restart.
func (s *Fake) SetDowntime(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.downtime = d
}

// SetBadConfig makes the configuration check fail, so restarts are refused.
func (s *Fake) SetBadConfig(bad bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.badConfig = bad
}

func (s *Fake) isBadConfig() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.badConfig
}

// Restarts returns the restarts asked so far: "core", "safe_mode", "host".
func (s *Fake) Restarts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.restarts...)
}

func (s *Fake) restart(kind string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.restarts = append(s.restarts, kind)
	s.downUntil = time.Now().Add(s.downtime)
}

func (s *Fake) down() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Now().Before(s.downUntil)
}

// Skipped returns whether update.skip was called for the entity.
func (s *Fake) Skipped(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.skipped[id]
}

// Checks returns the update checks so far: "store" for an app store reload,
// "entities" for an update_entity call.
func (s *Fake) Checks() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.checks...)
}

// Notified returns the notify calls so far, with "service" added.
func (s *Fake) Notified() []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]map[string]any(nil), s.notified...)
}

// Server is a running fake Home Assistant.
type Server struct {
	*httptest.Server
	*Fake
}

// Installed returns the bodies of update.install calls so far.
func (s *Fake) Installed() []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]map[string]any(nil), s.installed...)
}

func (s *Fake) states() []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	upd := func(id, title, inst, latest string, on bool, feat int, picture string) map[string]any {
		st := "off"
		if on && !s.skipped[id] {
			st = "on"
		}
		a := map[string]any{"title": title, "installed_version": inst, "latest_version": latest, "supported_features": feat, "in_progress": false, "release_url": "https://example.com/notes"}
		if picture != "" {
			a["entity_picture"] = picture
		}
		return map[string]any{"entity_id": id, "state": st, "attributes": a}
	}
	ago := func(d time.Duration) string { return time.Now().Add(-d).UTC().Format(time.RFC3339Nano) }
	return []map[string]any{
		{"entity_id": "light.kitchen", "state": "on", "attributes": map[string]any{}},
		{"entity_id": "light.woonkamer", "state": "unavailable", "attributes": map[string]any{"friendly_name": "Woonkamer lamp"}, "last_changed": ago(50 * time.Hour)},
		{"entity_id": "sensor.woonkamer_lamp_rssi", "state": "unavailable", "attributes": map[string]any{}, "last_changed": ago(49 * time.Hour)},
		{"entity_id": "sensor.zolder_temperature", "state": "unavailable", "attributes": map[string]any{}, "last_changed": ago(40 * time.Minute)},
		{"entity_id": "sensor.gang_temperature", "state": "unavailable", "attributes": map[string]any{}, "last_changed": ago(3 * time.Hour)},
		{"entity_id": "sensor.gang_humidity", "state": "51", "attributes": map[string]any{}, "last_changed": ago(time.Minute)},
		{"entity_id": "sensor.voordeur_battery", "state": "8", "attributes": map[string]any{"device_class": "battery", "unit_of_measurement": "%", "friendly_name": "Voordeur sensor Battery"}},
		{"entity_id": "sensor.gang_battery", "state": "64", "attributes": map[string]any{"device_class": "battery", "unit_of_measurement": "%", "friendly_name": "Gang Battery"}},
		{"entity_id": "binary_sensor.rookmelder_battery", "state": "on", "attributes": map[string]any{"device_class": "battery", "friendly_name": "Rookmelder hal battery"}},
		upd("update.home_assistant_core_update", "Home Assistant Core", "2026.11.3", "2026.12.1", true, 1|8|16, ""),
		upd("update.home_assistant_operating_system_update", "Home Assistant Operating System", "17.1", "17.2", true, 1|4|16, ""),
		upd("update.home_assistant_supervisor_update", "Home Assistant Supervisor", "2026.12.0", "2026.12.0", false, 1, ""),
		upd("update.zigbee2mqtt_update", "Zigbee2MQTT", "2.6.1", "2.7.0", true, 1|8, "/api/hassio/addons/45df7312_zigbee2mqtt/icon"),
		upd("update.mushroom_update", "Mushroom", "4.5.0", "4.5.0", false, 1, ""),
		// Home Assistant cannot install this one; it is done on the NAS.
		upd("update.synology_drive_server_update", "Synology Drive Server", "4.0.3-27892", "4.0.4-27894", true, 0, ""),
	}
}

// New starts a fake Home Assistant; it is closed when the test ends.
func New(t *testing.T) *Server {
	f := NewFake()
	s := &Server{Server: httptest.NewServer(f), Fake: f}
	t.Cleanup(s.Close)
	return s
}

// NewFake returns the fake as a plain handler, e.g. for a dev server.
func NewFake() *Fake {
	s := &Fake{skipped: map[string]bool{}, downtime: 10 * time.Second, backups: []fakeBackup{
		{id: "a", name: "Old backup", date: "2026-12-01T03:00:00Z", auto: true},
		{id: "b", name: "Automatic backup 2026.11.3", date: "2026-12-09T03:00:00.123456+00:00", auto: true},
	}}
	mux := http.NewServeMux()
	auth := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if s.down() {
				http.Error(w, "502: Bad Gateway", http.StatusBadGateway)
				return
			}
			if a := r.Header.Get("Authorization"); a != "Bearer "+Token && a != "Bearer "+UserToken {
				http.Error(w, "401: Unauthorized", http.StatusUnauthorized)
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(loginPage))
	})
	mux.HandleFunc("GET /service_worker.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
	})
	mux.HandleFunc("GET /auth/providers", func(w http.ResponseWriter, r *http.Request) {
		list := []map[string]any{{"name": "Home Assistant Local", "id": nil, "type": "homeassistant"}}
		s.mu.Lock()
		if s.trusted {
			list = append(list, map[string]any{"name": "Trusted Networks", "id": nil, "type": "trusted_networks"})
		}
		s.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"providers": list, "preselect_remember_me": true})
	})
	// Tells what arrived, for tests that open the fake through HassFleet.
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		n, _ := io.Copy(io.Discard, r.Body)
		w.Header().Add("Set-Cookie", "ha=1; Path=/; Domain=example.com; HttpOnly")
		w.Header().Add("Set-Cookie", "__Host-hassfleet=evil; Path=/; Secure")
		w.Header().Add("Set-Cookie", "hassfleet_open=evil; Path=/")
		_ = json.NewEncoder(w).Encode(map[string]any{"method": r.Method, "host": r.Host, "query": r.URL.RawQuery, "path": r.URL.EscapedPath(), "headers": r.Header, "size": n})
	})
	mux.HandleFunc("GET /slow", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("a"))
		_ = http.NewResponseController(w).Flush()
		time.Sleep(900 * time.Millisecond)
		_, _ = w.Write([]byte("b"))
	})
	mux.HandleFunc("GET /api/config", auth(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"version": "2026.11.3", "location_name": "Thuis", "time_zone": "Europe/Amsterdam",
			"external_url": "https://thuis.example.nl", "internal_url": nil,
			"components": []string{"template", "sensor.template", "mqtt", "zha", "backup"},
		})
	}))
	mux.HandleFunc("GET /api/backup/download/{id}", auth(func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		_, list, _ := s.backupState()
		for _, b := range list {
			if b.id == id && r.URL.Query().Get("agent_id") == "hassio.local" {
				s.mu.Lock()
				s.downloads = append(s.downloads, id)
				content := backupContent(id, s.damaged)
				s.mu.Unlock()
				w.Header().Set("Content-Length", fmt.Sprint(len(content)))
				_, _ = w.Write(content)
				return
			}
		}
		http.Error(w, "404: Not Found", http.StatusNotFound)
	}))
	// Supervisor endpoints, under /sv for tests that set SupervisorURL.
	mux.HandleFunc("GET /sv/info", auth(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"hassos": "17.1", "machine": "generic-x86-64", "supervisor": "2026.12.0"}})
	}))
	mux.HandleFunc("GET /sv/host/info", auth(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"hostname": "homeassistant", "operating_system": "Home Assistant OS 17.1", "disk_total": 31.3, "disk_used": 27.4}})
	}))
	mux.HandleFunc("GET /sv/core/stats", auth(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"cpu_percent": 4.2, "memory_usage": 1288490188, "memory_limit": 4080218931, "memory_percent": 31.6}})
	}))
	mux.HandleFunc("GET /api/states", auth(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(s.states())
	}))
	mux.HandleFunc("GET /api/services", auth(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"domain": "light", "services": map[string]any{"turn_on": map[string]any{}}},
			{"domain": "notify", "services": map[string]any{"mobile_app_pixel": map[string]any{}, "persistent_notification": map[string]any{}, "send_message": map[string]any{}}},
		})
	}))
	mux.HandleFunc("POST /api/services/notify/{service}", auth(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		body["service"] = r.PathValue("service")
		s.mu.Lock()
		s.notified = append(s.notified, body)
		s.mu.Unlock()
		_, _ = w.Write([]byte("[]"))
	}))
	mux.HandleFunc("POST /api/services/homeassistant/update_entity", auth(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.checks = append(s.checks, "entities")
		s.mu.Unlock()
		_, _ = w.Write([]byte("[]"))
	}))
	mux.HandleFunc("POST /api/config/core/check_config", auth(func(w http.ResponseWriter, r *http.Request) {
		if s.isBadConfig() {
			_ = json.NewEncoder(w).Encode(map[string]any{"result": "invalid", "errors": "Integration error: foo - Integration 'foo' not found."})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": "valid", "errors": nil})
	}))
	restart := func(kind string) http.HandlerFunc {
		return auth(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer "+Token {
				http.Error(w, "401: Unauthorized", http.StatusUnauthorized)
				return
			}
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if kind == "core" && body["safe_mode"] == true {
				kind = "safe_mode"
			}
			if s.isBadConfig() && kind != "host" {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"message": "The system cannot restart because the configuration is not valid: Integration error: foo"})
				return
			}
			s.restart(kind)
			_, _ = w.Write([]byte("[]"))
		})
	}
	mux.HandleFunc("POST /api/services/homeassistant/restart", restart("core"))
	mux.HandleFunc("POST /api/services/hassio/host_reboot", restart("host"))
	mux.HandleFunc("POST /api/services/update/skip", auth(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			EntityID []string `json:"entity_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.mu.Lock()
		for _, id := range body.EntityID {
			s.skipped[id] = true
		}
		s.mu.Unlock()
		_, _ = w.Write([]byte("[]"))
	}))
	// The template the client sends to find device pages: answer it for
	// the known entities, one "entity|url|name" line each.
	mux.HandleFunc("POST /api/template", auth(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Variables struct {
				IDs []string `json:"ids"`
			} `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		for _, id := range body.Variables.IDs {
			if id == "update.synology_drive_server_update" {
				_, _ = w.Write([]byte(id + "|http://192.168.1.20:5000|DS920+\n"))
			} else {
				_, _ = w.Write([]byte(id + "||\n"))
			}
		}
	}))
	mux.HandleFunc("POST /api/services/update/install", auth(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.mu.Lock()
		s.installed = append(s.installed, body)
		s.mu.Unlock()
		_, _ = w.Write([]byte("[]"))
	}))
	// Like Home Assistant, which does not look at the page the websocket is from.
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	mux.HandleFunc("/api/websocket", func(w http.ResponseWriter, r *http.Request) {
		c, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.WriteJSON(map[string]string{"type": "auth_required"})
		var a struct {
			Type        string `json:"type"`
			AccessToken string `json:"access_token"`
		}
		if c.ReadJSON(&a) != nil || (a.AccessToken != Token && a.AccessToken != UserToken) {
			_ = c.WriteJSON(map[string]string{"type": "auth_invalid"})
			return
		}
		_ = c.WriteJSON(map[string]string{"type": "auth_ok"})
		for {
			var msg map[string]any
			if c.ReadJSON(&msg) != nil {
				return
			}
			res := map[string]any{"id": msg["id"], "type": "result", "success": true}
			switch msg["type"] {
			case "repairs/list_issues":
				res["result"] = map[string]any{"issues": []map[string]any{
					{"domain": "template", "issue_id": "deprecated_yaml", "translation_key": "deprecated_yaml", "translation_placeholders": map[string]string{"name": "sensor.power"}, "severity": "warning", "ignored": false},
					{"domain": "hue", "issue_id": "old", "translation_key": "old", "severity": "error", "ignored": true},
				}}
			case "frontend/get_translations":
				res["result"] = map[string]any{"resources": map[string]string{
					"component.template.issues.deprecated_yaml.title":       "Template {name} still uses YAML",
					"component.template.issues.deprecated_yaml.description": "Move {name} from configuration.yaml to the UI, then restart Home Assistant.",
				}}
			case "system_log/list":
				res["result"] = []map[string]any{
					{"name": "homeassistant.components.solaredge.coordinator", "message": []string{"Error fetching SolarEdge overview data: 403 Forbidden"}, "level": "ERROR", "source": []any{"components/solaredge/coordinator.py", 63}, "timestamp": 1765350000.5, "count": 12, "first_occurred": 1765300000.0},
					{"name": "homeassistant.config_entries", "message": []string{"Config entry 'SolarEdge' for solaredge integration not ready yet: Could not connect to the SolarEdge API; Retrying in background"}, "level": "WARNING", "source": []any{"config_entries.py", 640}, "timestamp": 1765349000.0, "count": 3, "first_occurred": 1765300000.0},
					{"name": "homeassistant.components.template.sensor", "message": []string{"Template sensor.power uses the deprecated YAML format"}, "level": "WARNING", "source": []any{"components/template/sensor.py", 210}, "timestamp": 1765340000.0, "count": 1, "first_occurred": 1765340000.0},
					{"name": "homeassistant.components.mqtt", "message": []string{"Unrelated MQTT message"}, "level": "ERROR", "source": []any{"components/mqtt/client.py", 12}, "timestamp": 1765341000.0, "count": 1, "exception": "Traceback (most recent call last):\n  File \"x.py\", line 1\nValueError: boom"},
				}
			case "cloud/status":
				res["result"] = map[string]any{"logged_in": true, "remote_domain": "abc123.ui.nabu.casa", "prefs": map[string]any{"remote_enabled": true}}
			case "config_entries/get":
				res["result"] = []map[string]any{
					{"entry_id": "e1", "domain": "solaredge", "title": "SolarEdge", "state": "setup_retry", "reason": "Could not connect to the SolarEdge API", "disabled_by": nil},
					{"entry_id": "e2", "domain": "hue", "title": "Hue Bridge", "state": "loaded", "disabled_by": nil},
					{"entry_id": "e3", "domain": "cast", "title": "Old cast", "state": "setup_error", "disabled_by": "user"},
				}
			case "auth/current_user":
				res["result"] = map[string]any{"id": "u1", "name": map[bool]string{true: "Owner", false: "HassFleet"}[a.AccessToken == Token], "is_owner": a.AccessToken == Token, "is_admin": a.AccessToken == Token}
			case "supervisor/api":
				if a.AccessToken == UserToken {
					res["success"] = false
					res["error"] = map[string]string{"code": "unauthorized", "message": "Unauthorized"}
				} else if msg["endpoint"] == "/store/reload" && msg["method"] == "post" {
					s.mu.Lock()
					s.checks = append(s.checks, "store")
					s.mu.Unlock()
					res["result"] = map[string]any{}
				} else {
					res["success"] = false
					res["error"] = map[string]string{"code": "unknown_error", "message": "not in the fake"}
				}
			case "backup/info":
				state, list, failed := s.backupState()
				backups := []map[string]any{}
				s.mu.Lock()
				damaged := s.damaged
				s.mu.Unlock()
				for _, b := range list {
					backups = append(backups, map[string]any{"backup_id": b.id, "name": b.name, "date": b.date, "with_automatic_settings": b.auto,
						"agents": map[string]any{"hassio.local": map[string]any{"protected": b.protected(), "size": len(backupContent(b.id, damaged))}}})
				}
				info := map[string]any{"backups": backups, "state": state}
				if failed != "" {
					info["last_action_event"] = map[string]any{"manager_state": "create_backup", "state": "failed", "reason": failed}
				}
				res["result"] = info
			case "backup/generate_with_automatic_settings", "backup/generate":
				if a.AccessToken == UserToken {
					res["success"] = false
					res["error"] = map[string]string{"code": "unauthorized", "message": "Unauthorized"}
					break
				}
				s.startBackup(msg["type"] == "backup/generate_with_automatic_settings")
				res["result"] = map[string]any{"backup_job_id": "job"}
			case "backup/config/info":
				res["result"] = map[string]any{"config": map[string]any{"create_backup": map[string]any{"agent_ids": []string{"hassio.local"}, "password": "secret"}}}
			case "config/entity_registry/list":
				dev := func(id, dev, platform string) map[string]any {
					return map[string]any{"entity_id": id, "device_id": dev, "platform": platform, "disabled_by": nil}
				}
				res["result"] = []map[string]any{
					dev("light.woonkamer", "d1", "zha"), dev("sensor.woonkamer_lamp_rssi", "d1", "zha"),
					dev("sensor.zolder_temperature", "d2", "zwave_js"),
					dev("sensor.gang_temperature", "d3", "zha"), dev("sensor.gang_humidity", "d3", "zha"), dev("sensor.gang_battery", "d3", "zha"),
					dev("sensor.voordeur_battery", "d4", "zha"), dev("binary_sensor.rookmelder_battery", "d5", "zwave_js"),
					{"entity_id": "light.kitchen", "device_id": nil, "platform": "hue", "disabled_by": nil},
				}
			case "config/device_registry/list":
				dev := func(id, name string) map[string]any {
					return map[string]any{"id": id, "name": name, "name_by_user": nil, "disabled_by": nil}
				}
				res["result"] = []map[string]any{dev("d1", "Woonkamer lamp"), dev("d2", "Thermostaat zolder"), dev("d3", "Gang sensor"), dev("d4", "Voordeur sensor"), dev("d5", "Rookmelder hal")}
			case "manifest/list":
				res["result"] = []map[string]any{{"domain": "zha", "name": "Zigbee Home Automation"}, {"domain": "zwave_js", "name": "Z-Wave"}}
			default:
				res["success"] = false
				res["error"] = map[string]string{"code": "unknown_command", "message": "Unknown command."}
			}
			_ = c.WriteJSON(res)
		}
	})
	s.Handler = mux
	return s
}
