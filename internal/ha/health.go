package ha

// Health: how busy Home Assistant is, devices that stopped responding,
// batteries that run low, and the warnings and errors in its log.

import (
	"context"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// BatteryLow is the level, in percent, at or below which a battery is low.
const BatteryLow = 20

// maxHealthItems caps each list, so a broken network does not make one
// status message huge.
const maxHealthItems = 100

// Health is read along with the status. Older connectors leave it nil.
type Health struct {
	// Stats is how much Home Assistant itself uses; only on Home Assistant
	// OS and Supervised, through the connector app.
	Stats *CoreStats `json:"stats,omitempty"`
	// Devices whose entities are all unavailable, last one down first.
	Unavailable []DeviceIssue `json:"unavailable"`
	// Batteries at or below BatteryLow, lowest first.
	LowBattery []Battery `json:"low_battery"`
}

// CoreStats is the processor and memory use of Home Assistant Core.
type CoreStats struct {
	CPUPercent    float64 `json:"cpu_percent"`
	MemoryPercent float64 `json:"memory_percent"`
	MemoryUsed    float64 `json:"memory_used"`  // MB
	MemoryLimit   float64 `json:"memory_limit"` // MB
}

// DeviceIssue is a device that does not respond.
type DeviceIssue struct {
	Name        string    `json:"name"`
	Integration string    `json:"integration,omitempty"`
	Since       time.Time `json:"since"`
}

// Battery is a device with a low battery.
type Battery struct {
	Name        string `json:"name"`
	Integration string `json:"integration,omitempty"`
	Level       int    `json:"level"` // -1 when the device only says "low"
}

// LogSummary counts the entries of Home Assistant's system log and shows
// the latest. The system log keeps warnings and errors, each message once
// with a count.
type LogSummary struct {
	Errors   int        `json:"errors"`
	Warnings int        `json:"warnings"`
	Recent   []LogEntry `json:"recent"` // newest errors first, then warnings; at most 3
}

// coreStats reads the processor and memory use from the Supervisor. It needs
// the connector app's "homeassistant" role; it returns nil otherwise.
func (c *Client) coreStats(ctx context.Context) *CoreStats {
	var out struct {
		Data struct {
			CPU      float64 `json:"cpu_percent"`
			MemUsage float64 `json:"memory_usage"`
			MemLimit float64 `json:"memory_limit"`
			MemPct   float64 `json:"memory_percent"`
		} `json:"data"`
	}
	if err := c.do(ctx, c.http, "GET", c.SupervisorURL+"/core/stats", nil, &out); err != nil {
		return nil
	}
	mb := func(b float64) float64 { return math.Round(b/1024/1024*10) / 10 }
	return &CoreStats{CPUPercent: out.Data.CPU, MemoryPercent: out.Data.MemPct, MemoryUsed: mb(out.Data.MemUsage), MemoryLimit: mb(out.Data.MemLimit)}
}

type registryEntity struct {
	EntityID   string  `json:"entity_id"`
	DeviceID   *string `json:"device_id"`
	Platform   string  `json:"platform"`
	DisabledBy *string `json:"disabled_by"`
}

type registryDevice struct {
	ID         string  `json:"id"`
	Name       *string `json:"name"`
	NameByUser *string `json:"name_by_user"`
	DisabledBy *string `json:"disabled_by"`
}

// deviceHealth finds devices that do not respond and low batteries, from
// the entity and device registries and the current states.
func deviceHealth(ws *wsConn, states []stateObj) (*Health, error) {
	var ents []registryEntity
	if err := ws.call(map[string]any{"type": "config/entity_registry/list"}, &ents); err != nil {
		return nil, err
	}
	var devs []registryDevice
	if err := ws.call(map[string]any{"type": "config/device_registry/list"}, &devs); err != nil {
		return nil, err
	}
	h := evaluateHealth(ents, devs, states)

	// Integration names, such as "Zigbee Home Automation" for zha.
	domains := map[string]bool{}
	for _, d := range h.Unavailable {
		domains[d.Integration] = true
	}
	for _, b := range h.LowBattery {
		domains[b.Integration] = true
	}
	delete(domains, "")
	if len(domains) > 0 {
		list := make([]string, 0, len(domains))
		for d := range domains {
			list = append(list, d)
		}
		var mans []struct {
			Domain string `json:"domain"`
			Name   string `json:"name"`
		}
		if err := ws.call(map[string]any{"type": "manifest/list", "integrations": list}, &mans); err == nil {
			names := map[string]string{}
			for _, mf := range mans {
				names[mf.Domain] = mf.Name
			}
			for i := range h.Unavailable {
				if n := names[h.Unavailable[i].Integration]; n != "" {
					h.Unavailable[i].Integration = n
				}
			}
			for i := range h.LowBattery {
				if n := names[h.LowBattery[i].Integration]; n != "" {
					h.LowBattery[i].Integration = n
				}
			}
		}
	}
	return h, nil
}

func evaluateHealth(ents []registryEntity, devs []registryDevice, states []stateObj) *Health {
	h := &Health{Unavailable: []DeviceIssue{}, LowBattery: []Battery{}}
	byID := make(map[string]stateObj, len(states))
	for _, s := range states {
		byID[s.EntityID] = s
	}
	devName, devOff := map[string]string{}, map[string]bool{}
	for _, d := range devs {
		switch {
		case d.NameByUser != nil && *d.NameByUser != "":
			devName[d.ID] = *d.NameByUser
		case d.Name != nil:
			devName[d.ID] = *d.Name
		}
		devOff[d.ID] = d.DisabledBy != nil
	}
	type tally struct {
		total, down int
		since       time.Time
		platform    string
	}
	per := map[string]*tally{}
	entDevice := map[string]string{}
	entPlatform := map[string]string{}
	for _, e := range ents {
		entPlatform[e.EntityID] = e.Platform
		if e.DeviceID == nil || e.DisabledBy != nil || devOff[*e.DeviceID] {
			continue
		}
		entDevice[e.EntityID] = *e.DeviceID
		s, ok := byID[e.EntityID]
		if !ok {
			continue
		}
		t := per[*e.DeviceID]
		if t == nil {
			t = &tally{platform: e.Platform}
			per[*e.DeviceID] = t
		}
		t.total++
		if s.State == "unavailable" {
			t.down++
			if s.LastChanged.After(t.since) {
				t.since = s.LastChanged
			}
		}
	}
	for id, t := range per {
		if t.total > 0 && t.down == t.total {
			name := devName[id]
			if name == "" {
				name = "Unnamed device"
			}
			h.Unavailable = append(h.Unavailable, DeviceIssue{Name: name, Integration: t.platform, Since: t.since.UTC()})
		}
	}
	sort.Slice(h.Unavailable, func(i, j int) bool {
		if !h.Unavailable[i].Since.Equal(h.Unavailable[j].Since) {
			return h.Unavailable[i].Since.After(h.Unavailable[j].Since)
		}
		return h.Unavailable[i].Name < h.Unavailable[j].Name
	})

	// One entry per device: its lowest battery.
	low := map[string]Battery{}
	for _, s := range states {
		if str(s.Attributes, "device_class") != "battery" {
			continue
		}
		level := 0
		switch {
		case strings.HasPrefix(s.EntityID, "sensor."):
			if str(s.Attributes, "unit_of_measurement") != "%" {
				continue
			}
			f, err := strconv.ParseFloat(s.State, 64)
			if err != nil || f > BatteryLow {
				continue
			}
			level = int(math.Round(f))
		case strings.HasPrefix(s.EntityID, "binary_sensor."):
			if s.State != "on" {
				continue
			}
			level = -1
		default:
			continue
		}
		key, name := s.EntityID, ""
		if d := entDevice[s.EntityID]; d != "" {
			key, name = "device:"+d, devName[d]
		}
		if name == "" {
			name = strings.TrimSuffix(strings.TrimSuffix(str(s.Attributes, "friendly_name"), " Battery"), " battery")
		}
		if name == "" {
			name = s.EntityID
		}
		b := Battery{Name: name, Integration: entPlatform[s.EntityID], Level: level}
		if old, ok := low[key]; !ok || (old.Level == -1 && level >= 0) || (level >= 0 && level < old.Level) {
			low[key] = b
		}
	}
	for _, b := range low {
		h.LowBattery = append(h.LowBattery, b)
	}
	sort.Slice(h.LowBattery, func(i, j int) bool {
		a, b := h.LowBattery[i].Level, h.LowBattery[j].Level
		if a == -1 {
			a = 0
		}
		if b == -1 {
			b = 0
		}
		if a != b {
			return a < b
		}
		return h.LowBattery[i].Name < h.LowBattery[j].Name
	})
	if len(h.Unavailable) > maxHealthItems {
		h.Unavailable = h.Unavailable[:maxHealthItems]
	}
	if len(h.LowBattery) > maxHealthItems {
		h.LowBattery = h.LowBattery[:maxHealthItems]
	}
	return h
}

// logEntry turns a system log record into a LogEntry, with the message and
// traceback clipped to the given lengths.
func logEntry(r logRecord, msgMax, exMax int) LogEntry {
	src := ""
	if len(r.Source) >= 1 {
		if f, ok := r.Source[0].(string); ok {
			src = f
			if len(r.Source) >= 2 {
				if n, ok := r.Source[1].(float64); ok {
					src = f + ":" + strconv.Itoa(int(n))
				}
			}
		}
	}
	sec := int64(r.Timestamp)
	e := LogEntry{
		Level: r.Level, Logger: r.Name, Message: clip(strings.Join(r.Message, "\n"), msgMax), Source: src,
		Time:  time.Unix(sec, int64((r.Timestamp-float64(sec))*1e9)).UTC(),
		Count: r.Count,
	}
	if ex := strings.TrimSpace(r.Exception); ex != "" && exMax > 0 {
		// The end of a traceback says what went wrong.
		if len(ex) > exMax {
			ex = "…" + ex[len(ex)-exMax:]
		}
		e.Exception = ex
	}
	return e
}

func isError(level string) bool {
	return level == "ERROR" || level == "CRITICAL" || level == "FATAL"
}

// sortLogs puts errors before warnings, each newest first.
func sortLogs(list []LogEntry) {
	sort.SliceStable(list, func(i, j int) bool {
		if isError(list[i].Level) != isError(list[j].Level) {
			return isError(list[i].Level)
		}
		return list[i].Time.After(list[j].Time)
	})
}

func summarizeLogs(raw []logRecord) *LogSummary {
	s := &LogSummary{Recent: []LogEntry{}}
	all := make([]LogEntry, 0, len(raw))
	for _, r := range raw {
		if isError(r.Level) {
			s.Errors++
		} else {
			s.Warnings++
		}
		all = append(all, logEntry(r, 300, 0))
	}
	sortLogs(all)
	if len(all) > 3 {
		all = all[:3]
	}
	s.Recent = append(s.Recent, all...)
	return s
}

// Logs returns all entries of Home Assistant's system log: errors first,
// then warnings, each newest first.
func (c *Client) Logs(ctx context.Context) ([]LogEntry, error) {
	ws, err := c.dialWS(ctx)
	if err != nil {
		return nil, err
	}
	defer ws.c.Close()
	var raw []logRecord
	if err := ws.call(map[string]any{"type": "system_log/list"}, &raw); err != nil {
		return nil, err
	}
	out := make([]LogEntry, 0, len(raw))
	for _, r := range raw {
		out = append(out, logEntry(r, 2000, 3000))
	}
	sortLogs(out)
	return out, nil
}
