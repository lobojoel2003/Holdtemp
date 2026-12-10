// SPDX-License-Identifier: AGPL-3.0-or-later

// Package report builds the printable inspection report and CSV exports.
package report

import (
	"context"
	_ "embed"
	"encoding/csv"
	"fmt"
	"html/template"
	"io"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/config"
	"github.com/lobojoel2003/holdtemp/internal/i18n"
	"github.com/lobojoel2003/holdtemp/internal/model"
	"github.com/lobojoel2003/holdtemp/internal/store"
	"github.com/lobojoel2003/holdtemp/internal/temp"
)

//go:embed report.html.tmpl
var defaultTemplate string

// Options select what goes into a report.
type Options struct {
	From, To   time.Time // [From, To), normally local midnights
	Lang       string
	Unit       temp.Unit
	Loc        *time.Location
	Kitchen    string
	CheckTimes []string
	StoreEvery time.Duration
	Footer     string
	Version    string
	Now        time.Time
	Template   string // path to a custom template; empty = built in
}

// Report is the data handed to the HTML template. Values are already
// formatted in the report's language and unit, so custom templates only
// need to lay them out.
type Report struct {
	Lang       string
	Kitchen    string
	Period     string
	Generated  string
	From, To   string // YYYY-MM-DD, for the date pickers
	CheckTimes []string
	Units      []UnitSection
	Checks     []CheckRow
	Cooling    []CoolingRow
	Alerts     []AlertRow
	Stats      Stats
	Footer     string
	UnitsNote  string
	CoolNote   string
	Reached1   string
	Reached2   string
	Languages  []Language
}

// Language is an entry of the language picker.
type Language struct {
	Code, Name string
	Selected   bool
}

// Stats are the headline numbers.
type Stats struct {
	Units, Readings, Excursions, FailedChecks, Checks, Batches, FailedBatches int
}

// UnitSection is one unit's daily log.
type UnitSection struct {
	Name, Kind, Limit, Sensor string
	Manual                    bool
	Days                      []UnitDay
}

// UnitDay is one row of a unit's log.
type UnitDay struct {
	Date       string
	At         []Cell
	Low, High  Cell
	OutOfRange string
	Alarms     int
	NoData     bool
}

// Cell is a formatted temperature, flagged when out of range.
type Cell struct {
	Text string
	Bad  bool
}

// CheckRow is one manual check.
type CheckRow struct {
	Date, Time, Item, Kind, Temp, Limit, Action, Staff, Note string
	OK                                                       bool
}

// CoolingRow is one cooling batch.
type CoolingRow struct {
	Item, Profile, Date, Start, StartTemp, At2h, Reached1, Reached2, Status, Action, Staff, Note string
	Passed, Failed                                                                               bool
}

// AlertRow is one alarm.
type AlertRow struct {
	Subject, Problem, From, To, Duration, Worst, AckedBy, Action, Note string
	Ongoing                                                            bool
}

// Build gathers the records for a report.
func Build(ctx context.Context, st *store.Store, o Options) (*Report, error) {
	if o.Loc == nil {
		o.Loc = time.Local
	}
	if o.Unit == "" {
		o.Unit = temp.F
	}
	if o.Lang == "" {
		o.Lang = "en"
	}
	if o.StoreEvery <= 0 {
		o.StoreEvery = time.Minute
	}
	fm := i18n.Options{Lang: o.Lang, Unit: o.Unit, Loc: o.Loc}
	T := func(key string, args i18n.Args) string { return i18n.T(fm, key, args) }
	tf := func(c float64) string { return temp.Format(c, o.Unit) }
	lastDay := o.To.Add(-time.Nanosecond)
	r := &Report{
		Lang:       o.Lang,
		Kitchen:    o.Kitchen,
		Period:     T("report.period", i18n.Args{"from": fm.LongDate(o.From), "to": fm.LongDate(lastDay)}),
		Generated:  T("report.generated", i18n.Args{"at": fm.LongDate(o.Now) + " " + fm.Clock(o.Now), "version": o.Version}),
		From:       o.From.In(o.Loc).Format("2006-01-02"),
		To:         lastDay.In(o.Loc).Format("2006-01-02"),
		CheckTimes: o.CheckTimes,
		Footer:     o.Footer,
		UnitsNote:  T("report.unitsNote", i18n.Args{"every": fm.Duration(o.StoreEvery)}),
		CoolNote:   T("report.coolingNote", i18n.Args{"hot": i18n.Temp(temp.HotHoldMinC), "mid": i18n.Temp(temp.CoolStage1C), "cold": i18n.Temp(temp.CoolStage2C)}),
		Reached1:   T("report.reached", i18n.Args{"target": i18n.Temp(temp.CoolStage1C)}),
		Reached2:   T("report.reached", i18n.Args{"target": i18n.Temp(temp.CoolStage2C)}),
	}
	for _, l := range i18n.Languages {
		r.Languages = append(r.Languages, Language{Code: l, Name: i18n.Names[l], Selected: l == o.Lang})
	}
	if r.Kitchen == "" {
		r.Kitchen = "Holdtemp"
	}

	units, err := st.ListUnits(ctx, true)
	if err != nil {
		return nil, err
	}
	unitName := map[int64]string{}
	for _, u := range units {
		unitName[u.ID] = u.Name
	}
	alerts, err := st.ListAlerts(ctx, o.From, o.To)
	if err != nil {
		return nil, err
	}
	sensors, err := st.ListSensors(ctx)
	if err != nil {
		return nil, err
	}
	sensorModel := map[string]string{}
	for _, s := range sensors {
		sensorModel[s.ID] = strings.TrimSpace(s.Model + " " + s.ID)
		if s.Label != "" {
			sensorModel[s.ID] = s.Label + " (" + sensorModel[s.ID] + ")"
		}
	}

	// Days of the period, in the kitchen's time zone.
	var days []time.Time
	for d := o.From.In(o.Loc); d.Before(o.To); d = d.AddDate(0, 0, 1) {
		days = append(days, d)
	}
	checkMins := make([]int, 0, len(o.CheckTimes))
	for _, ct := range o.CheckTimes {
		if m, err := config.ParseClock(ct); err == nil {
			checkMins = append(checkMins, m)
		}
	}

	for _, u := range units {
		readings, err := st.Readings(ctx, u.ID, o.From, o.To)
		if err != nil {
			return nil, err
		}
		if u.Archived && len(readings) == 0 {
			continue
		}
		if u.SensorID == "" && len(readings) == 0 {
			continue // checked by hand: shown with the manual checks
		}
		r.Stats.Units++
		r.Stats.Readings += len(readings)
		sec := UnitSection{Name: u.Name, Kind: T("kind."+u.Kind, nil), Limit: limitText(u.MinC, u.MaxC, o.Unit), Sensor: sensorModel[u.SensorID]}
		if sec.Sensor == "" {
			sec.Sensor = u.SensorID
		}
		gap := 3 * o.StoreEvery
		for di, day := range days {
			next := day.AddDate(0, 0, 1)
			if di == len(days)-1 && next.After(o.To) {
				next = o.To
			}
			var dr []model.Reading
			for _, rd := range readings {
				if !rd.Time.Before(day) && rd.Time.Before(next) {
					dr = append(dr, rd)
				}
			}
			row := UnitDay{Date: fm.Date(day)}
			for _, m := range checkMins {
				at := day.Add(time.Duration(m) * time.Minute)
				rd := closest(dr, at, 15*time.Minute)
				if rd == nil {
					row.At = append(row.At, Cell{Text: "—"})
					continue
				}
				out, _ := u.Excursion(rd.TempC)
				row.At = append(row.At, Cell{Text: tf(rd.TempC), Bad: out})
			}
			if len(dr) == 0 {
				row.NoData = true
				row.Low, row.High, row.OutOfRange = Cell{Text: "—"}, Cell{Text: "—"}, "—"
			} else {
				lo, hi := math.Inf(1), math.Inf(-1)
				var outFor time.Duration
				for i, rd := range dr {
					lo, hi = math.Min(lo, rd.TempC), math.Max(hi, rd.TempC)
					if out, _ := u.Excursion(rd.TempC); out && i+1 < len(dr) {
						if d := dr[i+1].Time.Sub(rd.Time); d <= gap {
							outFor += d
						}
					}
				}
				lowOut, _ := u.Excursion(lo)
				highOut, _ := u.Excursion(hi)
				row.Low, row.High = Cell{Text: tf(lo), Bad: lowOut}, Cell{Text: tf(hi), Bad: highOut}
				row.OutOfRange = fm.Duration(outFor)
				if outFor == 0 {
					row.OutOfRange = "0"
				}
			}
			for _, a := range alerts {
				if a.UnitID != nil && *a.UnitID == u.ID && (a.Kind == model.AlertHigh || a.Kind == model.AlertLow) && !a.StartedAt.Before(day) && a.StartedAt.Before(next) {
					row.Alarms++
				}
			}
			sec.Days = append(sec.Days, row)
		}
		r.Units = append(r.Units, sec)
	}

	checks, err := st.ListChecks(ctx, o.From, o.To, nil)
	if err != nil {
		return nil, err
	}
	sort.Slice(checks, func(i, j int) bool { return checks[i].Time.Before(checks[j].Time) })
	for _, c := range checks {
		item := c.Item
		if c.UnitID != nil && item == "" {
			item = unitName[*c.UnitID]
		}
		r.Checks = append(r.Checks, CheckRow{
			Date: fm.Date(c.Time), Time: fm.Clock(c.Time), Item: item, Kind: T("check."+c.Kind, nil),
			Temp: tf(c.TempC), Limit: limitText(c.MinC, c.MaxC, o.Unit), OK: c.OK,
			Action: actionText(fm, c.Action), Staff: c.Staff, Note: c.Note,
		})
		r.Stats.Checks++
		if !c.OK {
			r.Stats.FailedChecks++
		}
	}

	batches, err := st.ListBatches(ctx, false, o.From, o.To)
	if err != nil {
		return nil, err
	}
	sort.Slice(batches, func(i, j int) bool { return batches[i].StartedAt.Before(batches[j].StartedAt) })
	for _, b := range batches {
		pts, err := st.ListCoolingPoints(ctx, b.ID)
		if err != nil {
			return nil, err
		}
		row := CoolingRow{
			Item: b.Item, Profile: T("profile."+b.Profile, nil), Date: fm.Date(b.StartedAt), Start: fm.Clock(b.StartedAt),
			StartTemp: tf(b.StartTempC), Status: T("status."+b.Status, nil), Action: actionText(fm, b.Action), Note: b.Note,
			Passed: b.Status == model.BatchPassed, Failed: b.Status == model.BatchFailed,
			At2h: "—", Reached1: "—", Reached2: "—",
		}
		if b.Profile == model.ProfileCooked {
			mark := b.StartedAt.Add(2 * time.Hour)
			var last *model.CoolingPoint
			for _, p := range pts {
				if !p.Time.After(mark) {
					last = p
				}
			}
			if last != nil && last != pts[0] {
				row.At2h = tf(last.TempC) + " (" + fm.Clock(last.Time) + ")"
			}
		} else {
			row.Reached1 = ""
		}
		if b.Stage1At != nil {
			row.Reached1 = fm.Clock(*b.Stage1At) + " (" + fm.Duration(b.Stage1At.Sub(b.StartedAt)) + ")"
		}
		if b.Stage2At != nil {
			row.Reached2 = fm.Clock(*b.Stage2At) + " (" + fm.Duration(b.Stage2At.Sub(b.StartedAt)) + ")"
		}
		staff := []string{}
		seen := map[string]bool{}
		for _, s := range append([]string{b.Staff}, pointStaff(pts)...) {
			if s != "" && !seen[s] {
				seen[s] = true
				staff = append(staff, s)
			}
		}
		row.Staff = strings.Join(staff, ", ")
		r.Cooling = append(r.Cooling, row)
		r.Stats.Batches++
		if b.Status == model.BatchFailed {
			r.Stats.FailedBatches++
		}
	}

	sort.Slice(alerts, func(i, j int) bool { return alerts[i].StartedAt.Before(alerts[j].StartedAt) })
	for _, a := range alerts {
		subject := ""
		if a.UnitID != nil {
			subject = unitName[*a.UnitID]
		} else if a.BatchID != nil {
			subject = a.Detail
		}
		row := AlertRow{Subject: subject, Problem: T("alertkind."+a.Kind, nil), From: fm.DateTime(a.StartedAt), AckedBy: a.AckedBy, Action: actionText(fm, a.Action), Worst: "—"}
		if a.PeakC != nil {
			row.Worst = tf(*a.PeakC)
		}
		if a.ResolvedAt != nil {
			row.To = fm.DateTime(*a.ResolvedAt)
			row.Duration = fm.Duration(a.ResolvedAt.Sub(a.StartedAt))
		} else {
			row.To, row.Ongoing = T("report.ongoing", nil), true
			row.Duration = fm.Duration(o.Now.Sub(a.StartedAt))
		}
		if a.BatchID == nil && a.Detail != "" && a.Kind != model.AlertOffline && a.Kind != model.AlertBattery {
			row.Note = a.Detail
		}
		if a.Kind == model.AlertHigh || a.Kind == model.AlertLow || a.Kind == model.AlertCooling {
			r.Stats.Excursions++
		}
		r.Alerts = append(r.Alerts, row)
	}
	return r, nil
}

func pointStaff(pts []*model.CoolingPoint) []string {
	out := make([]string, 0, len(pts))
	for _, p := range pts {
		out = append(out, p.Staff)
	}
	return out
}

func closest(rs []model.Reading, at time.Time, within time.Duration) *model.Reading {
	var best *model.Reading
	bestD := within + 1
	for i := range rs {
		d := rs[i].Time.Sub(at)
		if d < 0 {
			d = -d
		}
		if d <= within && d < bestD {
			best, bestD = &rs[i], d
		}
	}
	return best
}

func limitText(minC, maxC *float64, u temp.Unit) string {
	switch {
	case minC != nil && maxC != nil:
		return temp.Format(*minC, u) + " – " + temp.Format(*maxC, u)
	case maxC != nil:
		return "≤ " + temp.Format(*maxC, u)
	case minC != nil:
		return "≥ " + temp.Format(*minC, u)
	}
	return "—"
}

func actionText(o i18n.Options, a string) string {
	if a == "" {
		return ""
	}
	return o.Format(i18n.Action(a))
}

// Render writes the report as HTML.
func Render(w io.Writer, r *Report, o Options) error {
	src := defaultTemplate
	if o.Template != "" {
		b, err := os.ReadFile(o.Template)
		if err != nil {
			return fmt.Errorf("report template: %w", err)
		}
		src = string(b)
	}
	fm := i18n.Options{Lang: o.Lang, Unit: o.Unit, Loc: o.Loc}
	tpl, err := template.New("report").Funcs(template.FuncMap{
		"t": func(key string) string { return i18n.T(fm, key, nil) },
	}).Parse(src)
	if err != nil {
		return fmt.Errorf("report template: %w", err)
	}
	return tpl.Execute(w, r)
}

// CSV kinds.
var CSVKinds = []string{"readings", "checks", "cooling", "alerts"}

// WriteCSV exports raw records in [from, to). Temperatures are given in
// both units; times are RFC 3339 in the kitchen's time zone.
func WriteCSV(ctx context.Context, w io.Writer, st *store.Store, kind string, from, to time.Time, loc *time.Location) error {
	cw := csv.NewWriter(w)
	defer cw.Flush()
	ts := func(t time.Time) string { return t.In(loc).Format(time.RFC3339) }
	f1 := func(v float64) string { return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64) }
	opt := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return ts(*t)
	}
	optF := func(v *float64) string {
		if v == nil {
			return ""
		}
		return f1(*v)
	}
	units, err := st.ListUnits(ctx, true)
	if err != nil {
		return err
	}
	name := map[int64]string{}
	for _, u := range units {
		name[u.ID] = u.Name
	}
	unitOf := func(id *int64) string {
		if id == nil {
			return ""
		}
		return name[*id]
	}
	switch kind {
	case "readings":
		cw.Write([]string{"unit", "sensor", "time", "temp_c", "temp_f", "humidity"})
		for _, u := range units {
			rs, err := st.Readings(ctx, u.ID, from, to)
			if err != nil {
				return err
			}
			for _, r := range rs {
				cw.Write([]string{u.Name, r.SensorID, ts(r.Time), f1(r.TempC), f1(temp.CtoF(r.TempC)), optF(r.Humidity)})
			}
		}
	case "checks":
		cw.Write([]string{"time", "unit", "item", "kind", "temp_c", "temp_f", "ok", "staff", "action", "note"})
		cs, err := st.ListChecks(ctx, from, to, nil)
		if err != nil {
			return err
		}
		for i := len(cs) - 1; i >= 0; i-- {
			c := cs[i]
			cw.Write([]string{ts(c.Time), unitOf(c.UnitID), c.Item, c.Kind, f1(c.TempC), f1(temp.CtoF(c.TempC)), strconv.FormatBool(c.OK), c.Staff, c.Action, c.Note})
		}
	case "cooling":
		cw.Write([]string{"batch", "item", "profile", "started", "start_temp_c", "status", "fail_stage", "reached_70f", "reached_41f", "ended", "staff", "action", "note", "point_time", "point_temp_c", "point_staff", "point_source"})
		bs, err := st.ListBatches(ctx, false, from, to)
		if err != nil {
			return err
		}
		for _, b := range bs {
			pts, err := st.ListCoolingPoints(ctx, b.ID)
			if err != nil {
				return err
			}
			base := []string{strconv.FormatInt(b.ID, 10), b.Item, b.Profile, ts(b.StartedAt), f1(b.StartTempC), b.Status, strconv.Itoa(b.FailStage), opt(b.Stage1At), opt(b.Stage2At), opt(b.EndedAt), b.Staff, b.Action, b.Note}
			for _, p := range pts {
				cw.Write(append(append([]string{}, base...), ts(p.Time), f1(p.TempC), p.Staff, p.Source))
			}
			if len(pts) == 0 {
				cw.Write(append(base, "", "", "", ""))
			}
		}
	case "alerts":
		cw.Write([]string{"id", "unit", "batch", "kind", "severity", "started", "resolved", "acked", "acked_by", "peak_c", "action", "detail"})
		as, err := st.ListAlerts(ctx, from, to)
		if err != nil {
			return err
		}
		for _, a := range as {
			batch := ""
			if a.BatchID != nil {
				batch = strconv.FormatInt(*a.BatchID, 10)
			}
			cw.Write([]string{strconv.FormatInt(a.ID, 10), unitOf(a.UnitID), batch, a.Kind, a.Severity, ts(a.StartedAt), opt(a.ResolvedAt), opt(a.AckedAt), a.AckedBy, optF(a.PeakC), a.Action, a.Detail})
		}
	default:
		return fmt.Errorf("unknown export %q (want one of %v)", kind, CSVKinds)
	}
	return cw.Error()
}
