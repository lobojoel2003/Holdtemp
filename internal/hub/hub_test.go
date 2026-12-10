// SPDX-License-Identifier: AGPL-3.0-or-later

package hub

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/config"
	"github.com/lobojoel2003/holdtemp/internal/model"
	"github.com/lobojoel2003/holdtemp/internal/notify"
	"github.com/lobojoel2003/holdtemp/internal/store"
	"github.com/lobojoel2003/holdtemp/internal/temp"
)

type recorder struct {
	mu   sync.Mutex
	msgs []notify.Message
}

func (r *recorder) Notify(m notify.Message) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.msgs = append(r.msgs, m)
}

func (r *recorder) titles() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, m := range r.msgs {
		out = append(out, m.Title)
	}
	return out
}

func (r *recorder) count(title string) int {
	n := 0
	for _, t := range r.titles() {
		if t == title {
			n++
		}
	}
	return n
}

type fixture struct {
	t     *testing.T
	h     *Hub
	st    *store.Store
	rec   *recorder
	clock time.Time
	ctx   context.Context
}

func newFixture(t *testing.T, mutate func(*config.Config)) *fixture {
	t.Helper()
	cfg := config.Default()
	cfg.Kitchen.Timezone = "UTC"
	cfg.Kitchen.Hours = ""
	cfg.Alerts.DailySummary = ""
	cfg.HTTP.BaseURL = "http://hub.local"
	cfg.Units = []config.Unit{
		{Slug: "walk-in", Name: "Walk-in", Kind: "cooler", Sensor: "AA:BB", AlertDelay: 30 * time.Minute},
		{Slug: "steam", Name: "Steam table", Kind: "hot_holding", CheckEvery: 2 * time.Hour},
	}
	if mutate != nil {
		mutate(cfg)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	st, err := store.Open(ctx, "sqlite", filepath.Join(t.TempDir(), "h.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	f := &fixture{t: t, st: st, rec: &recorder{}, clock: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC), ctx: ctx}
	h, err := New(ctx, Options{Config: cfg, Store: st, Notifier: f.rec, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return f.clock }})
	if err != nil {
		t.Fatal(err)
	}
	f.h = h
	return f
}

func (f *fixture) advance(d time.Duration) { f.clock = f.clock.Add(d) }

func (f *fixture) read(sensor string, tempF float64) {
	f.h.Ingest(f.ctx, model.Reading{SensorID: sensor, Source: "test", Time: f.clock, TempC: temp.FtoC(tempF), BatteryMV: 2950})
}

func (f *fixture) openKinds(kind string) int {
	n := 0
	for _, a := range f.h.OpenAlerts() {
		if a.Kind == kind {
			n++
		}
	}
	return n
}

func (f *fixture) unit(slug string) UnitView {
	for _, u := range f.h.Units() {
		if u.Slug == slug {
			return u
		}
	}
	f.t.Fatalf("no unit %q", slug)
	return UnitView{}
}

func TestSeededUnitsHaveFoodCodeLimits(t *testing.T) {
	f := newFixture(t, nil)
	w := f.unit("walk-in")
	if w.MaxC == nil || *w.MaxC != temp.ColdHoldMaxC || w.MinC != nil || w.AlertDelay != 1800 || w.State != StateWaiting {
		t.Fatalf("walk-in %+v", w.Unit)
	}
	s := f.unit("steam")
	if s.MinC == nil || *s.MinC != temp.HotHoldMinC || s.CheckEvery != 7200 || s.State != StateManual {
		t.Fatalf("steam %+v state %s", s.Unit, s.State)
	}
}

func TestSeedKeepsAppEditsUntilConfigChanges(t *testing.T) {
	f := newFixture(t, nil)
	w := f.unit("walk-in")
	if _, err := f.h.UpdateUnit(f.ctx, w.ID, UnitInput{Name: "Big walk-in", Kind: "cooler", SensorID: "AA:BB", MaxC: w.MaxC, AlertDelay: 600}); err != nil {
		t.Fatal(err)
	}
	cfg := f.h.cfg
	h2, err := New(f.ctx, Options{Config: cfg, Store: f.st, Logger: f.h.log, Now: f.h.now})
	if err != nil {
		t.Fatal(err)
	}
	if u := h2.Units()[0]; u.Name != "Big walk-in" {
		t.Fatalf("app edit lost: %q", u.Name)
	}
	cfg.Units[0].Name = "Walk-in cooler"
	h3, err := New(f.ctx, Options{Config: cfg, Store: f.st, Logger: f.h.log, Now: f.h.now})
	if err != nil {
		t.Fatal(err)
	}
	if u := h3.Units()[0]; u.Name != "Walk-in cooler" {
		t.Fatalf("config change not applied: %q", u.Name)
	}
}

func TestWalkInDriftAlarmsAfterDelayAndRecovers(t *testing.T) {
	f := newFixture(t, nil)
	f.read("AA:BB", 38)
	if s := f.unit("walk-in").State; s != StateOK {
		t.Fatalf("state %s", s)
	}
	// A door opening: warm for 10 minutes, then back. No alarm.
	f.advance(time.Minute)
	f.read("AA:BB", 47)
	if s := f.unit("walk-in").State; s != StatePending {
		t.Fatalf("state %s", s)
	}
	f.advance(10 * time.Minute)
	f.read("AA:BB", 39)
	if f.rec.count("alert.high.title") != 0 || f.unit("walk-in").State != StateOK {
		t.Fatal("door opening raised an alarm")
	}
	// The compressor fails: above 41 °F for 30 minutes.
	for i := 0; i <= 30; i++ {
		f.advance(time.Minute)
		f.read("AA:BB", 42+float64(i)/10)
	}
	if f.rec.count("alert.high.title") != 1 || f.unit("walk-in").State != StateAlarm {
		t.Fatalf("titles %v", f.rec.titles())
	}
	alerts := f.h.OpenAlerts()
	if len(alerts) != 1 || alerts[0].Kind != model.AlertHigh || alerts[0].Severity != model.SevCritical {
		t.Fatalf("alerts %+v", alerts)
	}
	// Repeats every hour until acknowledged.
	f.advance(61 * time.Minute)
	f.read("AA:BB", 46)
	f.h.Tick(f.ctx)
	if n := f.rec.count("alert.high.title"); n != 2 {
		t.Fatalf("repeats %d", n)
	}
	if _, err := f.h.AckAlert(f.ctx, alerts[0].ID, "RM", "moved", "moved food to reach-in"); err != nil {
		t.Fatal(err)
	}
	f.advance(61 * time.Minute)
	f.read("AA:BB", 46)
	f.h.Tick(f.ctx)
	if n := f.rec.count("alert.high.title"); n != 2 {
		t.Fatalf("repeated after ack: %d", n)
	}
	// Peak tracked.
	if a := f.h.OpenAlerts()[0]; a.PeakC == nil || temp.CtoF(*a.PeakC) < 45.9 {
		t.Fatalf("peak %v", a.PeakC)
	}
	// 40.9 °F is inside the limit but not by the 0.5 °C margin: still open.
	f.read("AA:BB", 40.9)
	f.advance(10 * time.Minute)
	f.read("AA:BB", 40.9)
	if len(f.h.OpenAlerts()) != 1 {
		t.Fatal("cleared without margin")
	}
	// Clearly back in range for 5 minutes clears it.
	f.read("AA:BB", 38)
	f.advance(5 * time.Minute)
	f.read("AA:BB", 37.5)
	if len(f.h.OpenAlerts()) != 0 || f.rec.count("alert.recovered.title") != 1 {
		t.Fatalf("not recovered: %v", f.rec.titles())
	}
	all, _ := f.st.ListAlerts(f.ctx, f.clock.Add(-24*time.Hour), f.clock)
	if len(all) != 1 || all[0].AckedBy != "RM" || all[0].Action != "moved" || all[0].ResolvedAt == nil {
		t.Fatalf("stored alert %+v", all[0])
	}
}

func TestOfflineAndBattery(t *testing.T) {
	f := newFixture(t, nil)
	f.read("AA:BB", 38)
	f.advance(16 * time.Minute)
	f.h.Tick(f.ctx)
	if f.rec.count("alert.offline.title") != 1 || f.unit("walk-in").State != StateOffline {
		t.Fatalf("titles %v", f.rec.titles())
	}
	f.h.Tick(f.ctx)
	if f.rec.count("alert.offline.title") != 1 {
		t.Fatal("offline alert repeated")
	}
	f.advance(time.Minute)
	f.h.Ingest(f.ctx, model.Reading{SensorID: "AA:BB", Time: f.clock, TempC: 3, BatteryMV: 2400})
	if f.rec.count("alert.online.title") != 1 || f.rec.count("alert.battery.title") != 1 {
		t.Fatalf("titles %v", f.rec.titles())
	}
	if !f.unit("walk-in").LowBattery {
		t.Fatal("low battery not shown")
	}
	f.advance(time.Minute)
	f.h.Ingest(f.ctx, model.Reading{SensorID: "AA:BB", Time: f.clock, TempC: 3, BatteryMV: 3000})
	if len(f.h.OpenAlerts()) != 0 {
		t.Fatalf("open %+v", f.h.OpenAlerts())
	}
}

func TestUnassignedSensorIsDiscoveredAndStored(t *testing.T) {
	f := newFixture(t, nil)
	f.read("NEW:01", 70)
	ss := f.h.Sensors()
	found := false
	for _, s := range ss {
		if s.ID == "NEW:01" && s.UnitID == nil {
			found = true
		}
	}
	if !found {
		t.Fatalf("sensors %+v", ss)
	}
	if _, err := f.h.UpdateSensor(f.ctx, "NEW:01", "Spare tag", 0.5, false); err != nil {
		t.Fatal(err)
	}
	f.advance(2 * time.Minute)
	f.read("NEW:01", 70)
	x, _ := f.st.GetSensor(f.ctx, "NEW:01")
	if x.Label != "Spare tag" || x.LastTempC == nil || *x.LastTempC != temp.FtoC(70)+0.5 {
		t.Fatalf("sensor %+v", x)
	}
	if _, err := f.h.UpdateSensor(f.ctx, "NOPE", "", 0, false); err == nil {
		t.Fatal("unknown sensor updated")
	}
}

func TestCoolingPassesBothStages(t *testing.T) {
	f := newFixture(t, nil)
	tc := temp.FtoC(150)
	b, err := f.h.StartCooling(f.ctx, CoolingStart{Item: "Chili", TempC: &tc, Staff: "JL"})
	if err != nil {
		t.Fatal(err)
	}
	v := View(b)
	if len(v.Stages) != 2 || !v.Stages[0].Deadline.Equal(f.clock.Add(2*time.Hour)) || !v.Stages[1].Deadline.Equal(f.clock.Add(6*time.Hour)) {
		t.Fatalf("stages %+v", v.Stages)
	}
	f.advance(100 * time.Minute)
	f.h.Tick(f.ctx) // warns 30 min before the 2 h deadline
	if f.rec.count("cooling.warn.title") != 1 {
		t.Fatalf("titles %v", f.rec.titles())
	}
	if _, err := f.h.LogCoolingTemp(f.ctx, b.ID, temp.FtoC(68), "JL"); err != nil {
		t.Fatal(err)
	}
	f.advance(3 * time.Hour)
	if _, err := f.h.LogCoolingTemp(f.ctx, b.ID, temp.FtoC(40), "RM"); err != nil {
		t.Fatal(err)
	}
	got, _ := f.st.GetBatch(f.ctx, b.ID)
	if got.Status != model.BatchPassed || got.Stage1At == nil || got.Stage2At == nil || got.EndedAt == nil {
		t.Fatalf("batch %+v", got)
	}
	if f.rec.count("cooling.passed.title") != 1 || len(f.h.ActiveBatches()) != 0 {
		t.Fatal("pass not announced")
	}
	if _, err := f.h.LogCoolingTemp(f.ctx, b.ID, 3, "RM"); !IsValidation(err) {
		t.Fatalf("logged to finished batch: %v", err)
	}
	pts, _ := f.st.ListCoolingPoints(f.ctx, b.ID)
	if len(pts) != 3 {
		t.Fatalf("points %d", len(pts))
	}
}

func TestCoolingNudgesManualBatches(t *testing.T) {
	f := newFixture(t, nil)
	tc := temp.FtoC(135)
	if _, err := f.h.StartCooling(f.ctx, CoolingStart{Item: "Rice", TempC: &tc}); err != nil {
		t.Fatal(err)
	}
	f.advance(29 * time.Minute)
	f.h.Tick(f.ctx)
	if f.rec.count("cooling.nudge.title") != 0 {
		t.Fatal("nudged early")
	}
	f.advance(time.Minute)
	f.h.Tick(f.ctx)
	f.h.Tick(f.ctx)
	if f.rec.count("cooling.nudge.title") != 1 {
		t.Fatalf("titles %v", f.rec.titles())
	}
}

func TestCoolingStage1FailureThenReheat(t *testing.T) {
	f := newFixture(t, nil)
	tc := temp.FtoC(140)
	b, _ := f.h.StartCooling(f.ctx, CoolingStart{Item: "Beans", TempC: &tc})
	f.advance(90 * time.Minute)
	f.h.LogCoolingTemp(f.ctx, b.ID, temp.FtoC(80), "")
	f.advance(30 * time.Minute)
	f.h.Tick(f.ctx)
	got, _ := f.st.GetBatch(f.ctx, b.ID)
	if got.Status != model.BatchFailed || got.FailStage != 1 || f.rec.count("cooling.fail1.title") != 1 {
		t.Fatalf("batch %+v titles %v", got, f.rec.titles())
	}
	if f.openKinds(model.AlertCooling) != 1 {
		t.Fatal("no cooling alarm")
	}
	// A reading that arrives after the deadline cannot pass the stage.
	if _, err := f.h.LogCoolingTemp(f.ctx, b.ID, temp.FtoC(60), ""); !IsValidation(err) {
		t.Fatalf("err %v", err)
	}
	old, nb, err := f.h.ResolveCooling(f.ctx, b.ID, ActionReheatRestart, "RM", "reheated to 170", nil)
	if err != nil {
		t.Fatal(err)
	}
	if old.Action != ActionReheatRestart || nb == nil || nb.Status != model.BatchActive || nb.Item != "Beans" {
		t.Fatalf("old %+v new %+v", old, nb)
	}
	if f.openKinds(model.AlertCooling) != 0 || len(f.h.ActiveBatches()) != 1 {
		t.Fatal("alarm not cleared or batch not restarted")
	}
}

func TestCoolingStage2FailureMustBeDiscarded(t *testing.T) {
	f := newFixture(t, nil)
	tc := temp.FtoC(140)
	b, _ := f.h.StartCooling(f.ctx, CoolingStart{Item: "Soup", TempC: &tc})
	f.advance(time.Hour)
	f.h.LogCoolingTemp(f.ctx, b.ID, temp.FtoC(65), "")
	f.advance(5 * time.Hour)
	f.h.Tick(f.ctx)
	got, _ := f.st.GetBatch(f.ctx, b.ID)
	if got.Status != model.BatchFailed || got.FailStage != 2 || f.rec.count("cooling.fail2.title") != 1 {
		t.Fatalf("batch %+v", got)
	}
	if _, _, err := f.h.ResolveCooling(f.ctx, b.ID, ActionReheatRestart, "RM", "", nil); !IsValidation(err) {
		t.Fatalf("reheat after stage 2 allowed: %v", err)
	}
	if _, _, err := f.h.ResolveCooling(f.ctx, b.ID, ActionDiscard, "RM", "", nil); err != nil {
		t.Fatal(err)
	}
	got, _ = f.st.GetBatch(f.ctx, b.ID)
	if got.Status != model.BatchFailed || got.Action != ActionDiscard {
		t.Fatalf("batch %+v", got)
	}
}

func TestAmbientProfileAndSensorLinkedBatch(t *testing.T) {
	f := newFixture(t, nil)
	f.read("PROBE", 72)
	b, err := f.h.StartCooling(f.ctx, CoolingStart{Item: "Tuna salad", Profile: model.ProfileAmbient, SensorID: "PROBE"})
	if err != nil {
		t.Fatal(err)
	}
	if b.StartTempC != temp.FtoC(72) {
		t.Fatalf("start temp %v", b.StartTempC)
	}
	for i := 0; i < 20; i++ {
		f.advance(10 * time.Minute)
		f.read("PROBE", 72-float64(i)*2)
	}
	got, _ := f.st.GetBatch(f.ctx, b.ID)
	if got.Status != model.BatchPassed || got.Stage2At == nil || got.Stage1At != nil {
		t.Fatalf("batch %+v", got)
	}
	if f.rec.count("cooling.nudge.title") != 0 {
		t.Fatal("sensor batches should not nudge")
	}
	if _, err := f.h.StartCooling(f.ctx, CoolingStart{Item: "x", Profile: "sous-vide", TempC: &b.StartTempC}); !IsValidation(err) {
		t.Fatal("bad profile accepted")
	}
	if _, err := f.h.StartCooling(f.ctx, CoolingStart{Item: "x"}); !IsValidation(err) {
		t.Fatal("missing temperature accepted")
	}
}

func TestChecksAndReminders(t *testing.T) {
	f := newFixture(t, func(c *config.Config) { c.Kitchen.Hours = "06:00-23:00" })
	steam := f.unit("steam")
	// Created at noon with a 2 h interval: nothing due until 14:00.
	f.h.Tick(f.ctx)
	if f.rec.count("check.due.title") != 0 {
		t.Fatal("due too early")
	}
	f.advance(2 * time.Hour)
	f.h.Tick(f.ctx)
	if f.rec.count("check.due.title") != 1 || f.unit("steam").State != StateDue {
		t.Fatalf("titles %v", f.rec.titles())
	}
	f.h.Tick(f.ctx)
	if f.rec.count("check.due.title") != 1 {
		t.Fatal("due nudge repeated")
	}
	c, err := f.h.LogCheck(f.ctx, CheckInput{UnitID: &steam.ID, TempC: temp.FtoC(128), Staff: "Ana", Action: "reheat"})
	if err != nil {
		t.Fatal(err)
	}
	if c.OK || c.Kind != model.CheckHotHold || c.Item != "Steam table" || f.rec.count("check.failed.title") != 1 {
		t.Fatalf("check %+v", c)
	}
	if f.unit("steam").State != StateManual {
		t.Fatal("still due after check")
	}
	f.advance(2 * time.Hour)
	f.h.Tick(f.ctx)
	if f.rec.count("check.due.title") != 2 {
		t.Fatal("not due again")
	}
	c, err = f.h.LogCheck(f.ctx, CheckInput{Item: "Delivery: chicken", Kind: model.CheckReceiving, TempC: temp.FtoC(39), Staff: "JL"})
	if err != nil || !c.OK || c.MaxC == nil {
		t.Fatalf("receiving %+v %v", c, err)
	}
	if _, err := f.h.LogCheck(f.ctx, CheckInput{Kind: model.CheckReheat, TempC: 80}); !IsValidation(err) {
		t.Fatal("check without item accepted")
	}
	// After hours: no reminders.
	f.clock = time.Date(2026, 12, 8, 2, 30, 0, 0, time.UTC)
	before := f.rec.count("check.due.title")
	f.h.Tick(f.ctx)
	if f.rec.count("check.due.title") != before {
		t.Fatal("reminded after hours")
	}
}

func TestUnitCRUDValidation(t *testing.T) {
	f := newFixture(t, nil)
	five := 5.0
	u, err := f.h.CreateUnit(f.ctx, UnitInput{Name: "Reach-in (line)", Kind: "cooler", MaxC: &five})
	if err != nil || u.Slug != "reach-in-line" {
		t.Fatalf("%+v %v", u, err)
	}
	u2, err := f.h.CreateUnit(f.ctx, UnitInput{Name: "Reach-in line", Kind: "cooler"})
	if err != nil || u2.Slug != "reach-in-line-2" {
		t.Fatalf("slug %q %v", u2.Slug, err)
	}
	if _, err := f.h.CreateUnit(f.ctx, UnitInput{Name: "冷库", Kind: "freezer"}); err != nil {
		t.Fatal(err)
	}
	bad := []UnitInput{
		{Name: "", Kind: "cooler"},
		{Name: "x", Kind: "fridge"},
		{Name: "x", Kind: "cooler", SensorID: "AA:BB"}, // already on walk-in
		{Name: "x", Kind: "cooler", MinC: &five, MaxC: &five},
		{Name: "x", Kind: "cooler", CheckEvery: 60},
		{Name: "x", Kind: "cooler", Slug: "Bad Slug"},
	}
	for i, in := range bad {
		if _, err := f.h.CreateUnit(f.ctx, in); !IsValidation(err) {
			t.Errorf("bad[%d] accepted: %v", i, err)
		}
	}
	if err := f.h.ArchiveUnit(f.ctx, u2.ID); err != nil {
		t.Fatal(err)
	}
	for _, v := range f.h.Units() {
		if v.ID == u2.ID {
			t.Fatal("archived unit listed")
		}
	}
	if _, err := f.h.UpdateUnit(f.ctx, 999, UnitInput{Name: "x", Kind: "cooler"}); err == nil {
		t.Fatal("updated missing unit")
	}
}

func TestSettingsAndSummary(t *testing.T) {
	f := newFixture(t, nil)
	s, err := f.h.UpdateSettings(f.ctx, Settings{Name: "Rosa's", TempUnit: "c", Language: "es", Hours: "07:00-22:00", Staff: []string{"RM", " RM ", "", "Ana"}})
	if err != nil {
		t.Fatal(err)
	}
	if s.TempUnit != "C" || len(s.Staff) != 2 || f.h.Kitchen().Name != "Rosa's" {
		t.Fatalf("%+v", s)
	}
	if _, err := f.h.UpdateSettings(f.ctx, Settings{Name: "x", TempUnit: "K", Language: "en"}); !IsValidation(err) {
		t.Fatal("bad unit accepted")
	}
	h2, err := New(f.ctx, Options{Config: f.h.cfg, Store: f.st, Logger: f.h.log, Now: f.h.now})
	if err != nil || h2.Settings().Name != "Rosa's" {
		t.Fatalf("settings not persisted: %v", err)
	}
	f.read("AA:BB", 38)
	f.advance(time.Hour)
	f.read("AA:BB", 40)
	m, err := f.h.Summary(f.ctx, f.clock.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Lines) != 2 || m.Lines[0].Key != "summary.line" || m.Lines[1].Key != "summary.ok" {
		t.Fatalf("summary %+v", m.Lines)
	}
}

func TestDailySummarySentOnce(t *testing.T) {
	f := newFixture(t, func(c *config.Config) { c.Alerts.DailySummary = "06:30" })
	f.clock = time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC)
	f.h.Tick(f.ctx)
	if f.rec.count("summary.title") != 0 {
		t.Fatal("sent early")
	}
	f.clock = f.clock.Add(31 * time.Minute)
	f.h.Tick(f.ctx)
	f.h.Tick(f.ctx)
	if f.rec.count("summary.title") != 1 {
		t.Fatalf("sent %d times", f.rec.count("summary.title"))
	}
}

func TestBus(t *testing.T) {
	b := NewBus()
	ch, cancel := b.Subscribe()
	b.Publish(Event{Type: "x"})
	if e := <-ch; e.Type != "x" {
		t.Fatal(e)
	}
	for i := 0; i < 200; i++ { // never blocks
		b.Publish(Event{Type: "y"})
	}
	cancel()
	cancel()
	if b.Subscribers() != 0 {
		t.Fatal("not unsubscribed")
	}
}

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{"Walk-in Cooler": "walk-in-cooler", "  Línea (fría) ": "linea-fria", "冷库": "unit", "Prep / Line #2": "prep-line-2"} {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}
