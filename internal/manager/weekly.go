package manager

// The weekly summary: what needs attention, and one line per instance. By
// e-mail it is a table, through Home Assistant a short message.

import (
	"bytes"
	"fmt"
	"html/template"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// WeeklySettings says when the summary is sent.
type WeeklySettings struct {
	On       bool      `json:"on"`
	Day      int       `json:"day"`           // 0 is Sunday
	Hour     int       `json:"hour"`          // 0 to 23, in Data.TimeZone
	URL      string    `json:"url,omitempty"` // where the button in the mail goes
	LastSent time.Time `json:"last_sent,omitzero"`
}

func defaultWeekly() *WeeklySettings { return &WeeklySettings{Hour: 18} }

const (
	// weeklyLate is how long after its time a summary is still sent, for
	// when HassFleet was off.
	weeklyLate = 12 * time.Hour
	// weeklyRetry is the time between tries when sending fails.
	weeklyRetry = 30 * time.Minute
	// diskSoon is how many days ahead a disk that fills up needs attention.
	diskSoon = 14
)

type weekItem struct{ Instance, Title, Detail string }

type weekRow struct {
	Name      string
	Online    string
	OnlineBad bool
	Updates   string
	Backup    string
	BackupBad bool
	Notes     []string
}

type weekSummary struct {
	Title  string
	Period string
	Items  []weekItem
	Rows   []weekRow
	Done   int // updates installed
	Up     int
	Down   int
	URL    string
}

// onlineText is the share of the time an instance was online. It is only
// 100% when it was never offline.
func onlineText(up, down int) string {
	if up+down == 0 {
		return "–"
	}
	if down == 0 {
		return "100%"
	}
	return fmt.Sprintf("%.1f%%", math.Floor(float64(up)/float64(up+down)*1000)/10)
}

// hoursText says how long: "4 h 52 min", "12 min".
func hoursText(sec int) string {
	min := (sec + 30) / 60
	switch {
	case min < 60:
		return itoa(max(min, 1)) + " min"
	case min < 48*60 && min%60 > 0:
		return fmt.Sprintf("%d h %d min", min/60, min%60)
	case min < 48*60:
		return itoa(min/60) + " h"
	}
	return itoa(min/(24*60)) + " days"
}

func dayAgo(t, now time.Time) string {
	n := int(math.Round(dayStart(now).Sub(dayStart(t.In(now.Location()))).Hours() / 24))
	switch {
	case n <= 0:
		return "Today"
	case n == 1:
		return "Yesterday"
	}
	return itoa(n) + " days ago"
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return itoa(n) + " " + many
}

// weekly gathers the summary of the last seven days, today included.
func (m *Manager) weekly(now time.Time) weekSummary {
	now = now.In(m.zone())
	from := dayStart(now).AddDate(0, 0, -6)
	var list []Instance
	days := 7
	s := weekSummary{}
	m.store.View(func(d *Data) {
		days = d.BackupDays
		for _, in := range d.Instances {
			if in.Enrolled || in.Mode == "direct" {
				list = append(list, *in)
			}
		}
		if n := d.Notify; n != nil && n.Weekly != nil {
			s.URL = n.Weekly.URL
		}
	})
	for _, in := range list {
		v := m.view(in, days, lvlManage)
		m.mu.Lock()
		offline := m.getLive(in.ID).offlineSince
		m.mu.Unlock()
		hist := m.history.get(in.ID)
		row := weekRow{Name: in.Name, Backup: "–"}
		item := func(title, detail string) { s.Items = append(s.Items, weekItem{in.Name, title, detail}) }

		up, down, done, outages := 0, 0, 0, 0
		var worst bucket
		for _, b := range since(hist.Days, from) {
			up, down, done = up+b.Up, down+b.Down, done+b.Updates
			if b.Down >= int(downDay.Seconds()) {
				outages++
			}
			if b.Down > worst.Down {
				worst = b
			}
		}
		s.Up, s.Down, s.Done = s.Up+up, s.Down+down, s.Done+done
		row.Online = onlineText(up, down)
		row.OnlineBad = !v.Online
		if !v.Online {
			detail := "HassFleet cannot reach it"
			if !offline.IsZero() && now.Sub(offline) > time.Minute {
				detail += ", for " + roughDuration(now.Sub(offline)) + " now"
			} else if v.LastOK != nil {
				detail += "; last seen " + strings.ToLower(dayAgo(*v.LastOK, now))
			}
			item("offline", detail)
		}
		switch {
		case outages == 1:
			row.Notes = append(row.Notes, "Offline "+time.Unix(worst.T, 0).In(now.Location()).Weekday().String()+", "+hoursText(worst.Down))
		case outages > 1:
			row.Notes = append(row.Notes, fmt.Sprintf("Offline on %d days, %s", outages, hoursText(down)))
		}

		st := v.Status
		if st == nil {
			row.Updates = "–"
			s.Rows = append(s.Rows, row)
			continue
		}
		var ups []string
		if done > 0 {
			ups = append(ups, itoa(done)+" done")
		}
		if n := len(st.Updates); n > 0 {
			ups = append(ups, itoa(n)+" waiting")
		}
		if len(ups) == 0 {
			ups = []string{"Up to date"}
		}
		row.Updates = strings.Join(ups, ", ")

		if pct, ok := diskPercent(st); ok {
			f := diskForecast(hist.Days, now)
			used := itoa(pct) + "% used"
			switch {
			case pct >= diskFull && f != nil:
				item("disk almost full", used+", full in about "+aboutDays(f.Days))
			case pct >= diskFull:
				item("disk almost full", used)
			case f != nil && f.Days <= diskSoon:
				item("disk almost full", fmt.Sprintf("%s, reaches %d%% in about %s", used, f.Limit, aboutDays(f.Days)))
			case f != nil:
				row.Notes = append(row.Notes, fmt.Sprintf("Disk reaches %d%% in about %s", f.Limit, aboutDays(f.Days)))
			}
		}

		if b := st.Backup; b.Available {
			detail := fmt.Sprintf("HassFleet warns after %s", plural(days, "day", "days"))
			if b.LastFailed != "" {
				detail = "The last attempt failed: " + b.LastFailed
			}
			if b.LastBackup == nil {
				row.Backup = "None"
			} else {
				row.Backup = dayAgo(*b.LastBackup, now)
			}
			row.BackupBad = b.LastBackup == nil || now.Sub(*b.LastBackup) > time.Duration(days)*24*time.Hour
			if row.BackupBad {
				if b.LastBackup == nil {
					item("no backup yet", detail)
				} else {
					item("no backup for "+strings.TrimSuffix(row.Backup, " ago"), detail)
				}
			}
		}
		for _, c := range v.Copies {
			if c.Problem != "" {
				item("a backup copy is damaged", "The one of "+c.Date.In(now.Location()).Format("2 January")+": "+c.Problem)
			}
		}

		if h := st.Health; h != nil {
			for i, b := range h.LowBattery {
				if len(h.LowBattery) > 3 {
					row.Notes = append(row.Notes, itoa(len(h.LowBattery))+" batteries low")
					break
				}
				level := "low"
				if b.Level >= 0 {
					level = itoa(b.Level) + "%"
				}
				row.Notes = append(row.Notes, h.LowBattery[i].Name+" battery "+level)
			}
			if n := len(h.Unavailable); n > 0 {
				row.Notes = append(row.Notes, plural(n, "device does", "devices do")+" not respond")
			}
		}
		if n := len(st.FailedEntries); n > 0 {
			row.Notes = append(row.Notes, plural(n, "integration", "integrations")+" not set up")
		}
		if n := len(st.Issues); n > 0 {
			row.Notes = append(row.Notes, plural(n, "repair", "repairs"))
		}
		s.Rows = append(s.Rows, row)
	}
	switch n := len(s.Items); n {
	case 0:
		s.Title = "Your week: all good"
	case 1:
		s.Title = "Your week: 1 thing needs you"
	default:
		s.Title = fmt.Sprintf("Your week: %d things need you", n)
	}
	start := from.Format("2 January")
	if from.Month() == now.Month() {
		start = from.Format("2")
	}
	s.Period = start + " to " + now.Format("2 January") + " · " + plural(len(s.Rows), "instance", "instances")
	return s
}

// short is the message for Home Assistant: only what needs attention.
func (s weekSummary) short() string {
	if len(s.Items) == 0 {
		t := s.Period
		if s.Up+s.Down > 0 {
			t += ", " + onlineText(s.Up, s.Down) + " online"
		}
		if s.Done > 0 {
			t += ", " + plural(s.Done, "update", "updates") + " done"
		}
		return t
	}
	var lines []string
	for _, i := range s.Items {
		lines = append(lines, "• "+i.Instance+": "+i.Title+". "+i.Detail)
	}
	return strings.Join(lines, "\n")
}

// text is the plain part of the mail.
func (s weekSummary) text() string {
	var b strings.Builder
	b.WriteString(s.Title + "\n" + s.Period + "\n\n")
	for _, i := range s.Items {
		b.WriteString("! " + i.Instance + ": " + i.Title + "\n  " + i.Detail + "\n")
	}
	if len(s.Items) > 0 {
		b.WriteString("\n")
	}
	for _, r := range s.Rows {
		notes := "nothing"
		if len(r.Notes) > 0 {
			notes = strings.Join(r.Notes, "; ")
		}
		fmt.Fprintf(&b, "%s\n  Online: %s\n  Updates: %s\n  Backup: %s\n  Worth knowing: %s\n", r.Name, r.Online, r.Updates, r.Backup, notes)
	}
	if s.URL != "" {
		b.WriteString("\nOpen HassFleet: " + s.URL + "\n")
	}
	return b.String()
}

// weeklyHTML uses tables and styles on the elements, which is what mail
// programs understand.
var weeklyHTML = template.Must(template.New("weekly").Parse(`<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><meta name="color-scheme" content="light"><title>{{.Title}}</title></head>
<body style="margin:0;padding:0;background:#fafafa">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#fafafa"><tr><td align="center" style="padding:16px 8px">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:680px;background:#ffffff;border:1px solid #e0e0e0;border-radius:12px;font-family:Roboto,Helvetica,Arial,sans-serif;font-size:14px;line-height:20px;color:#141414"><tr><td style="padding:24px">
<div style="font-size:22px;line-height:28px">{{.Title}}</div>
<div style="color:#5e5e5e;padding:4px 0 16px">{{.Period}}</div>
{{range .Items}}<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="margin-bottom:8px"><tr><td width="24" valign="middle" style="background:#fff0dc;border-radius:10px 0 0 10px;padding:12px 0 12px 14px"><div style="width:22px;height:22px;border-radius:11px;background:#b26a00;color:#ffffff;font-weight:bold;line-height:22px;text-align:center">!</div></td><td style="background:#fff0dc;border-radius:0 10px 10px 0;padding:12px 14px"><b style="font-weight:500">{{.Instance}}: {{.Title}}</b><br><span style="color:#5e5e5e">{{.Detail}}</span></td></tr></table>
{{end}}<table width="100%" cellpadding="0" cellspacing="0" style="border-collapse:collapse;margin-top:8px"><tr>{{range $i, $h := .Head}}<th align="left" style="font-weight:400;font-size:12px;color:#5e5e5e;padding:8px 8px 8px {{if $i}}0{{else}}4px{{end}};border-bottom:1px solid #e0e0e0">{{$h}}</th>{{end}}</tr>
{{range .Rows}}<tr>
<td valign="top" style="padding:10px 8px 10px 4px;border-bottom:1px solid #e0e0e0">{{.Name}}</td>
<td valign="top" style="padding:10px 8px 10px 0;border-bottom:1px solid #e0e0e0;white-space:nowrap{{if .OnlineBad}};color:#c2361f{{end}}">{{.Online}}</td>
<td valign="top" style="padding:10px 8px 10px 0;border-bottom:1px solid #e0e0e0">{{.Updates}}</td>
<td valign="top" style="padding:10px 8px 10px 0;border-bottom:1px solid #e0e0e0{{if .BackupBad}};color:#c2361f{{end}}">{{.Backup}}</td>
<td valign="top" style="padding:10px 4px 10px 0;border-bottom:1px solid #e0e0e0">{{range $i, $n := .Notes}}{{if $i}}<br>{{end}}{{$n}}{{else}}<span style="color:#5e5e5e">Nothing</span>{{end}}</td>
</tr>
{{end}}</table>
{{if .URL}}<table role="presentation" cellpadding="0" cellspacing="0" style="margin-top:20px"><tr><td style="background:#0277a8;border-radius:20px"><a href="{{.URL}}" style="display:inline-block;padding:10px 20px;color:#ffffff;text-decoration:none;font-weight:500">Open HassFleet</a></td></tr></table>
{{end}}</td></tr></table>
<div style="font-family:Roboto,Helvetica,Arial,sans-serif;font-size:12px;line-height:18px;color:#5e5e5e;padding:12px 8px">Sent by HassFleet. Change this under Settings › Notifications.</div>
</td></tr></table></body></html>
`))

func (s weekSummary) html() string {
	var b bytes.Buffer
	err := weeklyHTML.Execute(&b, struct {
		weekSummary
		Head []string
	}{s, []string{"Instance", "Online", "Updates", "Backup", "Worth knowing"}})
	if err != nil {
		return ""
	}
	return b.String()
}

func (m *Manager) sendWeekly(now time.Time) map[string]error {
	s := m.weekly(now)
	return m.sendMessage(message{title: s.Title, body: s.short(), mailText: s.text(), mailHTML: s.html()}, "")
}

// lastSlot is the latest moment at or before now that a summary was due.
func lastSlot(now time.Time, day, hour int) time.Time {
	back := (int(now.Weekday()) - day + 7) % 7
	t := time.Date(now.Year(), now.Month(), now.Day()-back, hour, 0, 0, 0, now.Location())
	if t.After(now) {
		t = time.Date(now.Year(), now.Month(), now.Day()-back-7, hour, 0, 0, 0, now.Location())
	}
	return t
}

// checkWeekly sends the summary when it is time.
func (m *Manager) checkWeekly(now time.Time) {
	var wk WeeklySettings
	channels := false
	m.store.View(func(d *Data) {
		if n := d.Notify; n != nil && n.Weekly != nil {
			wk, channels = *n.Weekly, n.HAEnabled || n.MailEnabled
		}
	})
	if !wk.On || !channels {
		return
	}
	slot := lastSlot(now.In(m.zone()), wk.Day, wk.Hour)
	if !wk.LastSent.Before(slot) || now.Sub(slot) > weeklyLate || now.Sub(m.weeklyTried) < weeklyRetry {
		return
	}
	// Wait until the instances are back after a start.
	if now.Sub(m.started) < onlineGrace {
		return
	}
	m.weeklyTried = now
	var failed []string
	sent := false
	for ch, err := range m.sendWeekly(now) {
		if err == nil {
			sent = true
		} else {
			failed = append(failed, map[string]string{"ha": "Home Assistant", "mail": "e-mail"}[ch]+": "+err.Error())
		}
	}
	if len(failed) > 0 {
		m.addEvent(Event{Level: "warning", Text: "Weekly summary not sent through " + strings.Join(failed, "; ")})
	}
	if sent {
		_ = m.store.Update(func(d *Data) error { d.notify().Weekly.LastSent = now.UTC(); return nil })
		m.addEvent(Event{Level: "info", Text: "Weekly summary sent"})
	}
}

// ---- API (admin) ------------------------------------------------------------------

func (m *Manager) apiPutWeekly(w http.ResponseWriter, r *http.Request) {
	var req struct {
		On   bool   `json:"on"`
		Day  int    `json:"day"`
		Hour int    `json:"hour"`
		Zone string `json:"zone"`
		URL  string `json:"url"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Day < 0 || req.Day > 6 || req.Hour < 0 || req.Hour > 23 {
		writeErr(w, http.StatusBadRequest, "choose a day and a time")
		return
	}
	if req.Zone != "" {
		if _, err := time.LoadLocation(req.Zone); err != nil || req.Zone == "Local" {
			writeErr(w, http.StatusBadRequest, "unknown time zone")
			return
		}
	}
	u, err := url.Parse(req.URL)
	if req.URL != "" && (err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil) {
		writeErr(w, http.StatusBadRequest, "the address of HassFleet is not valid")
		return
	}
	changed := false
	err = m.store.Update(func(d *Data) error {
		n := d.notify()
		if n.Weekly == nil {
			n.Weekly = defaultWeekly()
		}
		wk := n.Weekly
		changed = wk.On != req.On || req.On && (wk.Day != req.Day || wk.Hour != req.Hour)
		if req.On && changed {
			// The first one is at the next time that is chosen, not at once
			// for a time that just passed.
			wk.LastSent = time.Now().UTC()
		}
		wk.On, wk.Day, wk.Hour = req.On, req.Day, req.Hour
		if req.URL != "" {
			wk.URL = u.Scheme + "://" + u.Host
		}
		if req.Zone != "" {
			d.TimeZone = req.Zone
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	switch {
	case changed && req.On:
		m.audit(r, "info", "", fmt.Sprintf("Weekly summary set to %s, %02d:00", time.Weekday(req.Day), req.Hour))
	case changed:
		m.audit(r, "info", "", "Weekly summary switched off")
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (m *Manager) apiSendWeekly(w http.ResponseWriter, r *http.Request) {
	res := m.sendWeekly(time.Now())
	if len(res) == 0 {
		writeErr(w, http.StatusBadRequest, "first switch on e-mail or Home Assistant above and save")
		return
	}
	var failed []string
	for ch, err := range res {
		if err != nil {
			failed = append(failed, map[string]string{"ha": "Home Assistant", "mail": "e-mail"}[ch]+": "+err.Error())
		}
	}
	if len(failed) > 0 {
		writeErr(w, http.StatusBadGateway, strings.Join(failed, "; "))
		return
	}
	m.audit(r, "info", "", "Weekly summary sent now")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
