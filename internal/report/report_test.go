// SPDX-License-Identifier: AGPL-3.0-or-later

package report

import (
	"bytes"
	"context"
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/model"
	"github.com/lobojoel2003/holdtemp/internal/store"
	"github.com/lobojoel2003/holdtemp/internal/temp"
)

func f(v float64) *float64 { return &v }

func seed(t *testing.T) (*store.Store, time.Time) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, "sqlite", filepath.Join(t.TempDir(), "r.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	day := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	u := &model.Unit{Slug: "walk-in", Name: "Walk-in", Kind: model.KindCooler, SensorID: "AA", MaxC: f(temp.ColdHoldMaxC)}
	if err := st.CreateUnit(ctx, u, day); err != nil {
		t.Fatal(err)
	}
	st.SaveSensorSeen(ctx, &model.Sensor{ID: "AA", Model: "RuuviTag", FirstSeen: day, LastSeen: day})
	var rs []model.Reading
	for i := 0; i < 24*60; i++ {
		tc := temp.FtoC(37)
		if i >= 120 && i < 180 { // 02:00–03:00 warm
			tc = temp.FtoC(45)
		}
		rs = append(rs, model.Reading{SensorID: "AA", Time: day.Add(time.Duration(i) * time.Minute), TempC: tc})
	}
	if err := st.InsertReadings(ctx, &u.ID, rs); err != nil {
		t.Fatal(err)
	}
	end := day.Add(3 * time.Hour)
	st.InsertAlert(ctx, &model.Alert{UnitID: &u.ID, Kind: model.AlertHigh, Severity: model.SevCritical, StartedAt: day.Add(2 * time.Hour), ResolvedAt: &end, PeakC: f(temp.FtoC(45)), AckedBy: "RM", Action: "service"})
	steam := &model.Unit{Slug: "steam", Name: "Steam table", Kind: model.KindHotHolding, MinC: f(temp.HotHoldMinC)}
	st.CreateUnit(ctx, steam, day)
	st.InsertCheck(ctx, &model.Check{UnitID: &steam.ID, Item: "Rice", Kind: model.CheckHotHold, Time: day.Add(12 * time.Hour), TempC: temp.FtoC(128), MinC: steam.MinC, OK: false, Staff: "Ana", Action: "reheat"})
	b := &model.Batch{Item: "Chili", Profile: model.ProfileCooked, StartedAt: day.Add(15 * time.Hour), StartTempC: temp.FtoC(150), Status: model.BatchPassed, Staff: "JL"}
	s1, s2 := day.Add(16*time.Hour+30*time.Minute), day.Add(19*time.Hour)
	b.Stage1At, b.Stage2At, b.EndedAt = &s1, &s2, &s2
	st.InsertBatch(ctx, b)
	st.InsertCoolingPoint(ctx, &model.CoolingPoint{BatchID: b.ID, Time: b.StartedAt, TempC: b.StartTempC, Staff: "JL"})
	st.InsertCoolingPoint(ctx, &model.CoolingPoint{BatchID: b.ID, Time: s1, TempC: temp.FtoC(68), Staff: "JL"})
	st.InsertCoolingPoint(ctx, &model.CoolingPoint{BatchID: b.ID, Time: s2, TempC: temp.FtoC(40), Staff: "RM"})
	return st, day
}

func TestBuildAndRender(t *testing.T) {
	st, day := seed(t)
	o := Options{From: day, To: day.AddDate(0, 0, 1), Lang: "en", Unit: temp.F, Loc: time.UTC, Kitchen: "Rosa's", CheckTimes: []string{"02:30", "14:00"}, Version: "v0.1.0", Now: day.Add(30 * time.Hour)}
	r, err := Build(context.Background(), st, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Units) != 1 || len(r.Units[0].Days) != 1 {
		t.Fatalf("units %+v", r.Units)
	}
	d := r.Units[0].Days[0]
	if d.At[0].Text != "45°F" || !d.At[0].Bad || d.At[1].Text != "37°F" || d.High.Text != "45°F" || !d.High.Bad || d.OutOfRange != "1 h" || d.Alarms != 1 {
		t.Fatalf("day %+v", d)
	}
	if len(r.Checks) != 1 || r.Checks[0].OK || r.Checks[0].Action != "Reheated" {
		t.Fatalf("checks %+v", r.Checks)
	}
	c := r.Cooling[0]
	if c.Status != "Passed" || !strings.HasPrefix(c.Reached1, "4:30 PM (1 h 30 min)") || c.Staff != "JL, RM" || !strings.HasPrefix(c.At2h, "68°F") {
		t.Fatalf("cooling %+v", c)
	}
	if len(r.Alerts) != 1 || r.Alerts[0].Duration != "1 h" || r.Alerts[0].Action != "Called for service" {
		t.Fatalf("alerts %+v", r.Alerts)
	}
	var buf bytes.Buffer
	if err := Render(&buf, r, o); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{"Rosa&#39;s", "Temperature and Cooling Log", "December 7, 2026", "Walk-in", "Reheated", "Chili", "Reviewed by"} {
		if !strings.Contains(html, want) {
			t.Errorf("report lacks %q", want)
		}
	}

	o.Lang, o.Unit = "zh", temp.C
	r, _ = Build(context.Background(), st, o)
	buf.Reset()
	Render(&buf, r, o)
	if !strings.Contains(buf.String(), "温度与冷却记录") || !strings.Contains(buf.String(), "7.2°C") {
		t.Fatal("chinese report")
	}
}

func TestCustomTemplate(t *testing.T) {
	st, day := seed(t)
	p := filepath.Join(t.TempDir(), "county.html")
	writeFile(t, p, `<h1>{{.Kitchen}}</h1>{{range .Units}}<p>{{.Name}} {{.Limit}}</p>{{end}}{{t "report.signature"}}`)
	o := Options{From: day, To: day.AddDate(0, 0, 1), Lang: "es", Unit: temp.F, Loc: time.UTC, Kitchen: "K", Template: p, Now: day}
	r, _ := Build(context.Background(), st, o)
	var buf bytes.Buffer
	if err := Render(&buf, r, o); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "<h1>K</h1><p>Walk-in ≤ 41°F</p>Firma" {
		t.Fatal(buf.String())
	}
	o.Template = filepath.Join(t.TempDir(), "missing")
	if err := Render(&buf, r, o); err == nil {
		t.Fatal("missing template accepted")
	}
}

func TestCSV(t *testing.T) {
	st, day := seed(t)
	for _, kind := range CSVKinds {
		var buf bytes.Buffer
		if err := WriteCSV(context.Background(), &buf, st, kind, day, day.AddDate(0, 0, 1), time.UTC); err != nil {
			t.Fatal(kind, err)
		}
		rows, err := csv.NewReader(&buf).ReadAll()
		if err != nil || len(rows) < 2 {
			t.Fatalf("%s: %d rows %v", kind, len(rows), err)
		}
	}
	if err := WriteCSV(context.Background(), &bytes.Buffer{}, st, "nope", day, day, time.UTC); err == nil {
		t.Fatal("unknown kind accepted")
	}
}

func writeFile(t *testing.T, p, s string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCheckColumnsFollowTheWallClockOnDSTDays(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, "sqlite", filepath.Join(t.TempDir(), "dst.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	loc, _ := time.LoadLocation("America/New_York")
	day := time.Date(2026, 3, 8, 0, 0, 0, 0, loc) // clocks spring forward at 2 AM
	u := &model.Unit{Slug: "w", Name: "W", Kind: model.KindCooler, SensorID: "S", MaxC: f(5)}
	st.CreateUnit(ctx, u, day)
	var rs []model.Reading
	for m := 0; m < 23*60; m += 10 {
		at := day.Add(time.Duration(m) * time.Minute)
		rs = append(rs, model.Reading{SensorID: "S", Time: at, TempC: float64(at.Hour())}) // temperature = local hour
	}
	st.InsertReadings(ctx, &u.ID, rs)
	r, err := Build(ctx, st, Options{From: day, To: day.AddDate(0, 0, 1), Lang: "en", Unit: temp.C, Loc: loc, CheckTimes: []string{"08:00"}, Now: day})
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Units[0].Days[0].At[0].Text; got != "8°C" {
		t.Fatalf("08:00 column shows the reading for %s", got)
	}
}

func TestOldReportsLeaveOutTodaysBatches(t *testing.T) {
	st, day := seed(t)
	ctx := context.Background()
	st.InsertBatch(ctx, &model.Batch{Item: "Soup", Profile: model.ProfileCooked, StartedAt: day.AddDate(0, 0, 5), StartTempC: 60, Status: model.BatchActive})
	r, _ := Build(ctx, st, Options{From: day, To: day.AddDate(0, 0, 1), Lang: "en", Unit: temp.F, Loc: time.UTC, Now: day.AddDate(0, 0, 5)})
	for _, c := range r.Cooling {
		if c.Item == "Soup" {
			t.Fatal("a batch from another week is in the report")
		}
	}
}
