package manager

// History: how full the disk is, how much memory Home Assistant uses and how
// long each instance was online. Kept per hour for a month and per day for a
// year, in history.json. It is written every 15 minutes and when HassFleet
// stops, to spare SD cards.

import (
	"encoding/json"
	"log"
	"math"
	"net/http"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/BlameTheDNS/HassFleet/internal/ha"
)

const (
	keepHours   = 31*24 + 1
	keepDays    = 371
	historySave = 15 * time.Minute
	// Connectors need a moment to come back after HassFleet starts. Until
	// then nothing is counted as offline.
	onlineGrace = 3 * time.Minute
	// downDay is how long an instance must be offline before a day counts
	// as one with an outage; a restart is shorter.
	downDay = 5 * time.Minute
)

// bucket is one hour or one day. Times nothing was measured, because
// HassFleet was off, are in neither Up nor Down.
type bucket struct {
	T       int64    `json:"t"`           // start, Unix time
	Disk    *float64 `json:"d,omitempty"` // percent in use, the last one measured
	Mem     *float64 `json:"m,omitempty"` // percent in use, average
	CPU     *float64 `json:"c,omitempty"` // percent in use, average
	N       int      `json:"n,omitempty"` // measurements in the averages
	Up      int      `json:"u,omitempty"` // seconds online
	Down    int      `json:"o,omitempty"` // seconds offline
	Updates int      `json:"p,omitempty"` // updates HassFleet installed; days only
}

type series struct {
	Hours []bucket `json:"hours"`
	Days  []bucket `json:"days"`
}

type history struct {
	mu    sync.Mutex
	path  string
	inst  map[string]*series
	dirty bool
}

func openHistory(path string) *history {
	h := &history{path: path}
	raw, err := os.ReadFile(path)
	if err != nil {
		raw = nil
	}
	h.load(raw)
	return h
}

func (h *history) load(raw []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.inst, h.dirty = map[string]*series{}, false
	if len(raw) > 0 && json.Unmarshal(raw, &h.inst) != nil {
		log.Printf("history.json is unreadable; starting a new history")
	}
	for id, s := range h.inst {
		if s == nil {
			delete(h.inst, id)
		}
	}
	if h.inst == nil {
		h.inst = map[string]*series{}
	}
}

func (h *history) dump() []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	raw, _ := json.Marshal(h.inst)
	return raw
}

// save writes the history when it changed.
func (h *history) save() {
	h.mu.Lock()
	dirty := h.dirty
	h.dirty = false
	h.mu.Unlock()
	if !dirty {
		return
	}
	if err := writeFile(h.path, h.dump()); err != nil {
		log.Printf("history not saved: %v", err)
	}
}

func (h *history) remove(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.inst, id)
	h.dirty = true
}

// at returns the bucket that starts at t, adding it when needed, and drops
// buckets beyond keep. Buckets are in order of time.
func at(list *[]bucket, t int64, keep int) *bucket {
	l := *list
	for i := len(l) - 1; i >= 0 && l[i].T >= t; i-- {
		if l[i].T == t {
			return &l[i]
		}
	}
	l = append(l, bucket{T: t})
	slices.SortFunc(l, func(a, b bucket) int { return int(a.T - b.T) })
	if len(l) > keep {
		l = slices.Clone(l[len(l)-keep:])
	}
	*list = l
	i, _ := slices.BinarySearchFunc(l, t, func(b bucket, t int64) int { return int(b.T - t) })
	return &l[min(i, len(l)-1)]
}

func dayStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// add changes the hour and the day that now falls in. now is in the time zone
// that days are counted in.
func (h *history) add(id string, now time.Time, fn func(*bucket)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.inst[id]
	if s == nil {
		s = &series{}
		h.inst[id] = s
	}
	fn(at(&s.Hours, now.Truncate(time.Hour).Unix(), keepHours))
	fn(at(&s.Days, dayStart(now).Unix(), keepDays))
	h.dirty = true
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// addStatus records what a status says about the disk, memory and processor.
func (h *history) addStatus(id string, now time.Time, st *ha.Status) {
	var disk *float64
	if st.Host != nil && st.Host.DiskTotal > 0 {
		v := round2(st.Host.DiskUsed / st.Host.DiskTotal * 100)
		disk = &v
	}
	var stats *ha.CoreStats
	if st.Health != nil {
		stats = st.Health.Stats
	}
	if disk == nil && stats == nil {
		return
	}
	h.add(id, now, func(b *bucket) {
		if disk != nil {
			v := *disk
			b.Disk = &v
		}
		if stats != nil {
			avg := func(p *float64, v float64) *float64 {
				if p != nil {
					v = *p + (v-*p)/float64(b.N+1)
				}
				v = round2(v)
				return &v
			}
			b.Mem, b.CPU = avg(b.Mem, stats.MemoryPercent), avg(b.CPU, min(stats.CPUPercent, 100))
			b.N++
		}
	})
}

func (h *history) addOnline(id string, now time.Time, online bool, d time.Duration) {
	s := int(d.Seconds() + 0.5)
	h.add(id, now, func(b *bucket) {
		if online {
			b.Up += s
		} else {
			b.Down += s
		}
	})
}

func (h *history) addUpdates(id string, now time.Time, n int) {
	h.add(id, now, func(b *bucket) { b.Updates += n })
}

// get returns a copy of what is known about an instance.
func (h *history) get(id string) series {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.inst[id]; s != nil {
		return series{Hours: slices.Clone(s.Hours), Days: slices.Clone(s.Days)}
	}
	return series{}
}

// since returns the buckets that start at or after t.
func since(list []bucket, t time.Time) []bucket {
	i, _ := slices.BinarySearchFunc(list, t.Unix(), func(b bucket, t int64) int { return int(b.T - t) })
	return list[i:]
}

// ---- what the numbers mean ------------------------------------------------------

// forecast says when a disk that keeps filling up reaches a limit: the
// percentage HassFleet warns at, or 100 when it is past that.
type forecast struct {
	Limit int     `json:"limit"`
	Days  int     `json:"days"`
	Slope float64 `json:"slope"` // percentage points a day
}

// forecastMax is how far ahead a forecast is still worth something.
const forecastMax = 60

// diskForecast looks at the last two weeks. It takes the median of the
// slopes between all pairs of days, so one large backup or clean-up does not
// decide the outcome, and says nothing when the disk does not clearly fill up.
func diskForecast(days []bucket, now time.Time) *forecast {
	var x, y []float64
	for _, b := range since(days, now.AddDate(0, 0, -14)) {
		if b.Disk != nil {
			x, y = append(x, float64(b.T)/86400), append(y, *b.Disk)
		}
	}
	n := len(x)
	if n < 4 || x[n-1]-x[0] < 3 {
		return nil
	}
	var slopes []float64
	up := 0
	for i := range x {
		for j := i + 1; j < n; j++ {
			s := (y[j] - y[i]) / (x[j] - x[i])
			slopes = append(slopes, s)
			if s > 0 {
				up++
			}
		}
	}
	slices.Sort(slopes)
	slope := slopes[len(slopes)/2]
	if slope < 0.05 || up*10 < len(slopes)*7 {
		return nil
	}
	f := &forecast{Limit: diskFull, Slope: round2(slope)}
	if y[n-1] >= diskFull {
		f.Limit = 100
	}
	left := (float64(f.Limit) - y[n-1]) / slope
	if left > forecastMax {
		return nil
	}
	f.Days = max(int(math.Round(left)), 1)
	return f
}

// aboutDays puts a number of days in words: "a day", "4 days", "3 weeks".
func aboutDays(n int) string {
	switch {
	case n <= 1:
		return "a day"
	case n < 14:
		return itoa(n) + " days"
	}
	return itoa((n+3)/7) + " weeks"
}

// usual is the range most values are in: without the lowest and the highest
// tenth.
func usual(list []float64) (lo, hi float64, ok bool) {
	if len(list) < 24 {
		return 0, 0, false
	}
	s := slices.Sorted(slices.Values(list))
	return s[len(s)/10], s[len(s)-1-len(s)/10], true
}

// ---- measuring ------------------------------------------------------------------

// zone is the time zone days are counted in and the weekly summary is sent
// in: the one of the browser that set the summary, or else the machine's.
func (m *Manager) zone() *time.Location {
	name := ""
	m.store.View(func(d *Data) { name = d.TimeZone })
	if name != "" {
		if loc, err := time.LoadLocation(name); err == nil {
			return loc
		}
	}
	return time.Local
}

// isOnline tells whether HassFleet reaches an instance. Call with m.mu held.
func (l *live) isOnline(mode string) bool {
	if mode == "direct" {
		return !l.lastOK.IsZero() && l.lastError == ""
	}
	return l.sess != nil
}

// sampleOnline adds the time since the previous sample to every instance.
func (m *Manager) sampleOnline(now time.Time) {
	last := m.lastSample
	m.lastSample = now
	d := now.Sub(last)
	if last.IsZero() || d <= 0 || d > 2*time.Minute || now.Sub(m.started) < onlineGrace {
		return
	}
	var list []Instance
	m.store.View(func(data *Data) {
		for _, in := range data.Instances {
			if in.Enrolled || in.Mode == "direct" {
				list = append(list, *in)
			}
		}
	})
	online := make([]bool, len(list))
	m.mu.Lock()
	for i, in := range list {
		online[i] = m.getLive(in.ID).isOnline(in.Mode)
	}
	m.mu.Unlock()
	now = now.In(m.zone())
	for i, in := range list {
		m.history.addOnline(in.ID, now, online[i], d)
	}
}

func (m *Manager) historyLoop() {
	for {
		time.Sleep(historySave)
		m.history.save()
	}
}

// Close saves what is not on disk yet.
func (m *Manager) Close() { m.history.save() }

// ---- API ------------------------------------------------------------------------

type historyPoint struct {
	T    int64    `json:"t"`
	Disk *float64 `json:"disk,omitempty"`
	Mem  *float64 `json:"mem,omitempty"`
}

// historyBar is a day, or a week when the range is a year.
type historyBar struct {
	From string `json:"from"` // 2026-12-22
	To   string `json:"to"`
	Up   int    `json:"up"`
	Down int    `json:"down"`
}

type historyView struct {
	From     int64          `json:"from"`
	To       int64          `json:"to"`
	Since    int64          `json:"since,omitempty"` // the first measurement of all
	Points   []historyPoint `json:"points"`
	Forecast *forecast      `json:"forecast,omitempty"`
	MemLow   *float64       `json:"mem_low,omitempty"`
	MemHigh  *float64       `json:"mem_high,omitempty"`
	Online   []historyBar   `json:"online"`
	Up       int            `json:"up"`
	Down     int            `json:"down"`
}

var historyRanges = map[string]int{"7d": 7, "30d": 30, "1y": 365}

func (s series) view(now time.Time, days int) historyView {
	from := now.AddDate(0, 0, -days)
	v := historyView{From: from.Unix(), To: now.Unix(), Points: []historyPoint{}, Online: []historyBar{}}
	if len(s.Days) > 0 {
		v.Since = s.Days[0].T
		if len(s.Hours) > 0 {
			v.Since = max(v.Since, min(s.Hours[0].T, v.Since+86400))
		}
	}
	src, step := since(s.Hours, from), int64(3600)
	switch {
	case days > 31:
		src, step = since(s.Days, from), 86400
	case days > 7:
		step = 6 * 3600
	}
	// Points in the same step become one: the last disk, the average memory.
	var mem []float64
	sum, n := 0.0, 0
	for _, b := range src {
		if b.Disk == nil && b.Mem == nil {
			continue
		}
		t := b.T
		if step == 6*3600 {
			t -= t % step
		}
		if len(v.Points) == 0 || v.Points[len(v.Points)-1].T != t {
			v.Points = append(v.Points, historyPoint{T: t})
			sum, n = 0, 0
		}
		p := &v.Points[len(v.Points)-1]
		if b.Disk != nil {
			p.Disk = b.Disk
		}
		if b.Mem != nil {
			mem = append(mem, *b.Mem)
			sum, n = sum+*b.Mem, n+1
			avg := round2(sum / float64(n))
			p.Mem = &avg
		}
	}
	if lo, hi, ok := usual(mem); ok {
		v.MemLow, v.MemHigh = &lo, &hi
	}
	v.Forecast = diskForecast(s.Days, now)

	// One bar per day up to and including today; per week for a year.
	per := 1
	if days > 31 {
		per = 7
	}
	first := dayStart(now).AddDate(0, 0, -(days/per)*per+1)
	for d := first; !d.After(now); d = d.AddDate(0, 0, per) {
		end := d.AddDate(0, 0, per)
		bar := historyBar{From: d.Format(time.DateOnly), To: end.AddDate(0, 0, -1).Format(time.DateOnly)}
		for _, b := range since(s.Days, d) {
			if b.T >= end.Unix() {
				break
			}
			bar.Up, bar.Down = bar.Up+b.Up, bar.Down+b.Down
		}
		v.Up, v.Down = v.Up+bar.Up, v.Down+bar.Down
		v.Online = append(v.Online, bar)
	}
	return v
}

func (m *Manager) apiHistory(w http.ResponseWriter, r *http.Request) {
	in, _, ok := m.need(w, r, lvlView)
	if !ok {
		return
	}
	days, ok := historyRanges[r.URL.Query().Get("range")]
	if !ok {
		writeErr(w, http.StatusBadRequest, "unknown range")
		return
	}
	writeJSON(w, http.StatusOK, m.history.get(in.ID).view(time.Now().In(m.zone()), days))
}
