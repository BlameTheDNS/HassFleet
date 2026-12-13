// Package hatest is a fake Home Assistant for tests: REST states, update
// installs and the websocket commands HassFleet uses.
package hatest

import (
	"encoding/json"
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
	return []map[string]any{
		{"entity_id": "light.kitchen", "state": "on", "attributes": map[string]any{}},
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
	s := &Fake{skipped: map[string]bool{}, downtime: 10 * time.Second}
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
	mux.HandleFunc("GET /api/config", auth(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"version": "2026.11.3", "location_name": "Thuis", "time_zone": "Europe/Amsterdam",
			"external_url": "https://thuis.example.nl", "internal_url": nil,
			"components": []string{"template", "sensor.template", "mqtt", "zha", "backup"},
		})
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
	up := websocket.Upgrader{}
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
				res["result"] = map[string]any{"backups": []map[string]any{
					{"backup_id": "a", "date": "2026-12-01T03:00:00Z"},
					{"backup_id": "b", "date": "2026-12-09T03:00:00Z"},
				}}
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
