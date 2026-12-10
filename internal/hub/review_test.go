// SPDX-License-Identifier: AGPL-3.0-or-later

package hub

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/config"
	"github.com/lobojoel2003/holdtemp/internal/model"
	"github.com/lobojoel2003/holdtemp/internal/temp"
)

// Published alerts and batches are copies, so encoding them while the hub
// keeps working is race free (run with -race).
func TestEventsDoNotShareState(t *testing.T) {
	f := newFixture(t, func(c *config.Config) { c.Units[0].AlertDelay = time.Minute })
	events, cancel := f.h.Bus().Subscribe()
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for e := range events {
			json.Marshal(e.Data)
		}
	}()
	tc := temp.FtoC(150)
	b, err := f.h.StartCooling(f.ctx, CoolingStart{Item: "Chili", TempC: &tc})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200; i++ {
		f.advance(time.Minute)
		f.read("AA:BB", 45+float64(i%7))
		if i%20 == 0 {
			f.h.LogCoolingTemp(f.ctx, b.ID, temp.FtoC(140-float64(i)/4), "JL")
		}
	}
	json.Marshal(b) // the returned batch is a copy too
	cancel()
	wg.Wait()
	if len(f.h.OpenAlerts()) == 0 {
		t.Fatal("no alarm opened")
	}
}

func TestCoolingCannotPassFromAColdProbe(t *testing.T) {
	f := newFixture(t, nil)
	f.read("PROBE", 38) // still in the walk-in
	if _, err := f.h.StartCooling(f.ctx, CoolingStart{Item: "Chili", SensorID: "PROBE"}); !IsValidation(err) {
		t.Fatalf("cold probe start accepted: %v", err)
	}
	cold := temp.FtoC(60)
	if _, err := f.h.StartCooling(f.ctx, CoolingStart{Item: "Chili", TempC: &cold}); !IsValidation(err) {
		t.Fatal("start below 70 °F accepted for cooked food")
	}
	// Started by hand at 150 °F with the probe linked but not yet in the pot.
	hot := temp.FtoC(150)
	b, err := f.h.StartCooling(f.ctx, CoolingStart{Item: "Chili", TempC: &hot, SensorID: "PROBE"})
	if err != nil {
		t.Fatal(err)
	}
	f.advance(time.Minute)
	f.read("PROBE", 38)
	// A gateway reading dated before the start.
	f.h.Ingest(f.ctx, model.Reading{SensorID: "PROBE", Time: b.StartedAt.Add(-5 * time.Second), TempC: temp.FtoC(30)})
	if got, _ := f.st.GetBatch(f.ctx, b.ID); got.Status != model.BatchActive || got.Stage1At != nil {
		t.Fatalf("batch passed from a cold probe: %+v", got)
	}
	// Once the probe is in the food it counts.
	f.advance(time.Minute)
	f.read("PROBE", 140)
	f.advance(80 * time.Minute)
	f.read("PROBE", 68)
	if got, _ := f.st.GetBatch(f.ctx, b.ID); got.Stage1At == nil {
		t.Fatalf("stage 1 not recorded: %+v", got)
	}
}

func TestResolveCoolingOnlyOnce(t *testing.T) {
	f := newFixture(t, nil)
	tc := temp.FtoC(150)
	b, _ := f.h.StartCooling(f.ctx, CoolingStart{Item: "Beans", TempC: &tc})
	f.advance(2*time.Hour + time.Minute)
	f.h.Tick(f.ctx)
	low := temp.FtoC(100)
	if _, _, err := f.h.ResolveCooling(f.ctx, b.ID, ActionReheatRestart, "RM", "", &low); !IsValidation(err) {
		t.Fatal("reheat to 100 °F accepted")
	}
	if _, _, err := f.h.ResolveCooling(f.ctx, b.ID, ActionDiscard, "RM", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.h.ResolveCooling(f.ctx, b.ID, ActionReheatRestart, "RM", "", nil); !IsValidation(err) {
		t.Fatal("reheat after discard accepted")
	}
	if n := len(f.h.ActiveBatches()); n != 0 {
		t.Fatalf("active batches %d", n)
	}
	if got, _ := f.st.GetBatch(f.ctx, b.ID); got.Action != ActionDiscard {
		t.Fatalf("action overwritten: %q", got.Action)
	}
}

func TestSkewedDeviceClockDoesNotFlapOffline(t *testing.T) {
	f := newFixture(t, nil)
	for i := 0; i < 60; i++ {
		f.h.Ingest(f.ctx, model.Reading{SensorID: "AA:BB", Time: f.clock.Add(-time.Hour), TempC: 3})
		f.h.Tick(f.ctx)
		f.advance(time.Minute)
	}
	if n := f.rec.count("alert.offline.title"); n != 0 {
		t.Fatalf("%d offline alerts from a slow clock", n)
	}
	last, _ := f.st.LastReading(f.ctx, f.unit("walk-in").ID)
	if f.clock.Sub(last.Time) > 2*time.Minute {
		t.Fatalf("reading stored at %v, hub time %v", last.Time, f.clock)
	}
	// Garbage values never reach storage.
	f.h.Ingest(f.ctx, model.Reading{SensorID: "AA:BB", Time: f.clock, TempC: 3, BatteryMV: 1e9, RSSI: 1e9})
	if x, _ := f.st.GetSensor(f.ctx, "AA:BB"); x.BatteryMV > 10000 {
		t.Fatalf("battery %d", x.BatteryMV)
	}
}

func TestAssignedSensorsAreAlwaysWatched(t *testing.T) {
	f := newFixture(t, nil)
	f.read("AA:BB", 38)
	if _, err := f.h.UpdateSensor(f.ctx, "AA:BB", "", 0, true); !IsValidation(err) {
		t.Fatalf("ignoring an assigned sensor: %v", err)
	}
	f.read("SPARE", 38)
	if _, err := f.h.UpdateSensor(f.ctx, "SPARE", "", 0, true); err != nil {
		t.Fatal(err)
	}
	five := 5.0
	if _, err := f.h.CreateUnit(f.ctx, UnitInput{Name: "Reach-in", Kind: "cooler", SensorID: "SPARE", MaxC: &five, AlertDelay: 60}); err != nil {
		t.Fatal(err)
	}
	for _, s := range f.h.Sensors() {
		if s.ID == "SPARE" && s.Ignored {
			t.Fatal("assigned sensor still ignored")
		}
	}
	for i := 0; i < 3; i++ {
		f.advance(time.Minute)
		f.read("SPARE", 60)
	}
	if f.unit("reach-in").State != StateAlarm {
		t.Fatalf("state %s", f.unit("reach-in").State)
	}
	// The config can't put one sensor on two units.
	c := config.Default()
	c.Units = []config.Unit{{Slug: "a", Name: "A", Sensor: "aa:bb:cc:dd:ee:ff"}, {Slug: "b", Name: "B", Sensor: "AABBCCDDEEFF"}}
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "already used") {
		t.Fatalf("duplicate sensor accepted: %v", err)
	}
}

func TestPeakIncludesTheAlarmDelay(t *testing.T) {
	f := newFixture(t, func(c *config.Config) { c.Units[0].AlertDelay = 10 * time.Minute })
	for _, tf := range []float64{50, 58, 45} {
		f.read("AA:BB", tf)
		f.advance(5 * time.Minute)
	}
	a := f.h.OpenAlerts()
	if len(a) != 1 || a[0].PeakC == nil || temp.CtoF(*a[0].PeakC) < 57.9 {
		t.Fatalf("alerts %+v", a)
	}
}

func TestAckNoteKeepsDetail(t *testing.T) {
	f := newFixture(t, nil)
	tc := temp.FtoC(150)
	f.h.StartCooling(f.ctx, CoolingStart{Item: "Rice", TempC: &tc})
	f.advance(2*time.Hour + time.Minute)
	f.h.Tick(f.ctx)
	var id int64
	for _, a := range f.h.OpenAlerts() {
		if a.Kind == model.AlertCooling {
			id = a.ID
		}
	}
	a, err := f.h.AckAlert(f.ctx, id, "RM", "", "moved to an ice bath")
	if err != nil {
		t.Fatal(err)
	}
	if a.Detail != "Rice" || a.Note != "moved to an ice bath" {
		t.Fatalf("detail %q note %q", a.Detail, a.Note)
	}
}

func TestIngestSurvivesCancelledRequest(t *testing.T) {
	f := newFixture(t, func(c *config.Config) { c.Units[0].AlertDelay = time.Minute })
	ctx, cancel := context.WithCancel(f.ctx)
	cancel()
	for i := 0; i < 3; i++ {
		f.h.Ingest(ctx, model.Reading{SensorID: "AA:BB", Time: f.clock, TempC: temp.FtoC(50)})
		f.advance(time.Minute)
	}
	open := f.h.OpenAlerts()
	if len(open) != 1 || open[0].ID == 0 {
		t.Fatalf("open %+v", open)
	}
	if _, err := f.st.GetAlert(f.ctx, open[0].ID); err != nil {
		t.Fatalf("alert not stored: %v", err)
	}
}

func TestLimitEditKeepsAValidAlarm(t *testing.T) {
	f := newFixture(t, func(c *config.Config) { c.Units[0].AlertDelay = time.Minute })
	for i := 0; i < 3; i++ {
		f.read("AA:BB", 50)
		f.advance(time.Minute)
	}
	u := f.unit("walk-in")
	six := temp.FtoC(43)
	if _, err := f.h.UpdateUnit(f.ctx, u.ID, UnitInput{Slug: u.Slug, Name: u.Name, Kind: u.Kind, SensorID: u.SensorID, MaxC: &six, AlertDelay: 60}); err != nil {
		t.Fatal(err)
	}
	if len(f.h.OpenAlerts()) != 1 {
		t.Fatal("alarm cleared although still out of range")
	}
	sixty := temp.FtoC(60)
	if _, err := f.h.UpdateUnit(f.ctx, u.ID, UnitInput{Slug: u.Slug, Name: u.Name, Kind: u.Kind, SensorID: u.SensorID, MaxC: &sixty, AlertDelay: 60}); err != nil {
		t.Fatal(err)
	}
	if len(f.h.OpenAlerts()) != 0 {
		t.Fatal("alarm kept although back in range")
	}
}
