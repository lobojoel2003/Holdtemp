// SPDX-License-Identifier: AGPL-3.0-or-later

// Package demo fills a fresh database with a believable week in a small
// kitchen, for `holdtemp demo`, screenshots and trying the app out.
package demo

import (
	"context"
	"encoding/json"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/config"
	"github.com/lobojoel2003/holdtemp/internal/model"
	"github.com/lobojoel2003/holdtemp/internal/sources"
	"github.com/lobojoel2003/holdtemp/internal/store"
	"github.com/lobojoel2003/holdtemp/internal/temp"
)

// Sensors are the simulated sensors. Prep cooler's door seal is failing:
// it has been drifting warm for the last 40 minutes.
func Sensors(now time.Time) []sources.SimSensor {
	driftFrom := now.Add(-40 * time.Minute)
	walkInFault := walkInFaultAt(now)
	return []sources.SimSensor{
		{ID: "D4:9A:1E:52:7B:30", Model: "RuuviTag", BaseF: 36.2, SwingF: 0.6, DoorF: 2.8, BatteryMV: 2987,
			Fault: func(t time.Time) float64 { return bump(t, walkInFault, 85*time.Minute, 9.5) }},
		{ID: "A4:C1:38:6E:21:0F", Model: "Xiaomi (pvvx firmware)", BaseF: 37.4, SwingF: 0.7, DoorF: 2.2, BatteryMV: 2911},
		{ID: "C3:31:5B:0A:94:E2", Model: "Govee H5075 family", BaseF: 37.9, SwingF: 0.5, DoorF: 1.8, BatteryMV: 0,
			Fault: func(t time.Time) float64 {
				if t.Before(driftFrom) {
					return 0
				}
				return minF(6.2, t.Sub(driftFrom).Minutes()*0.4)
			}},
		{ID: "7C:C6:B6:61:0D:3A", Model: "BTHome", BaseF: -4.5, SwingF: 1.0, DefrostF: 7.5, BatteryMV: 2840},
	}
}

// walkInFaultAt is when the walk-in's evaporator ices over: two nights
// before now, at 1:35 AM kitchen time.
func walkInFaultAt(now time.Time) time.Time {
	d := now.AddDate(0, 0, -2)
	return time.Date(d.Year(), d.Month(), d.Day(), 1, 35, 0, 0, now.Location())
}

func bump(t, start time.Time, d time.Duration, peak float64) float64 {
	if t.Before(start) || !t.Before(start.Add(d)) {
		return 0
	}
	x := t.Sub(start).Minutes() / d.Minutes()
	switch {
	case x < 0.55:
		return peak * x / 0.55
	case x < 0.75:
		return peak
	}
	return peak * (1 - (x-0.75)/0.25)
}

func minF(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

// Config returns the demo configuration (units are seeded by Seed).
func Config(listen string) *config.Config {
	c := config.Default()
	c.HTTP.Listen = listen
	c.BLE.Enabled = false
	c.Alerts.DailySummary = ""
	c.Kitchen.Name = "Rosa's Taqueria (demo)"
	c.Kitchen.Staff = []string{"RM", "JL", "Ana", "Wei"}
	c.Kitchen.Hours = "06:00-23:00"
	c.Units = []config.Unit{
		{Slug: "walk-in", Name: "Walk-in cooler", Kind: "cooler", Sensor: "D4:9A:1E:52:7B:30", AlertDelay: 30 * time.Minute},
		{Slug: "reach-in", Name: "Reach-in (line)", Kind: "cooler", Sensor: "A4:C1:38:6E:21:0F", AlertDelay: 30 * time.Minute},
		{Slug: "prep-cooler", Name: "Prep table cooler", Kind: "cooler", Sensor: "C3:31:5B:0A:94:E2", AlertDelay: 30 * time.Minute},
		{Slug: "freezer", Name: "Chest freezer", Kind: "freezer", Sensor: "7C:C6:B6:61:0D:3A", Max: "5F", AlertDelay: 45 * time.Minute},
		{Slug: "steam-table", Name: "Steam table", Kind: "hot_holding", CheckEvery: 2 * time.Hour},
	}
	return c
}

// Seed writes a week of history ending at now. Units must already exist
// (the hub seeds them from Config).
func Seed(ctx context.Context, st *store.Store, now time.Time) error {
	loc := now.Location()
	units, err := st.ListUnits(ctx, false)
	if err != nil {
		return err
	}
	bySlug := map[string]*model.Unit{}
	for _, u := range units {
		bySlug[u.Slug] = u
		if err := st.SetUnitCreated(ctx, u.ID, now.AddDate(0, 0, -8)); err != nil {
			return err
		}
	}
	start := now.AddDate(0, 0, -7).Truncate(time.Minute)
	sensors := Sensors(now)
	slugFor := map[string]string{sensors[0].ID: "walk-in", sensors[1].ID: "reach-in", sensors[2].ID: "prep-cooler", sensors[3].ID: "freezer"}
	history := map[string][]model.Reading{}
	for _, s := range sensors {
		u := bySlug[slugFor[s.ID]]
		var rs []model.Reading
		for t := start; t.Before(now); t = t.Add(time.Minute) {
			rs = append(rs, s.Reading(t))
		}
		if err := st.InsertReadings(ctx, &u.ID, rs); err != nil {
			return err
		}
		history[slugFor[s.ID]] = rs
		last := rs[len(rs)-1]
		tc := last.TempC
		pct := 0
		if s.BatteryMV == 0 { // Govee reports a percentage
			pct = 78
		}
		if err := st.SaveSensorSeen(ctx, &model.Sensor{ID: s.ID, Model: s.Model, Source: "simulator", FirstSeen: start, LastSeen: last.Time, LastTempC: &tc, Humidity: last.Humidity, BatteryMV: s.BatteryMV, BatteryPct: pct}); err != nil {
			return err
		}
	}
	if err := st.UpdateSensorSettings(ctx, sensors[0].ID, "Walk-in, top shelf", 0, false); err != nil {
		return err
	}

	day := func(daysAgo int, hh, mm int) time.Time {
		d := now.AddDate(0, 0, -daysAgo)
		return time.Date(d.Year(), d.Month(), d.Day(), hh, mm, 0, 0, loc)
	}
	f := func(v float64) *float64 { return &v }

	// The two alarms come from the simulated readings, so the charts, the
	// report and the alarm log agree.
	excursion := func(rs []model.Reading, from time.Time) (start, end, peak time.Time, peakC float64, ok bool) {
		var recovering time.Time
		for _, r := range rs {
			if r.Time.Before(from) {
				continue
			}
			switch {
			case r.TempC > temp.ColdHoldMaxC:
				if start.IsZero() {
					start = r.Time
				}
				recovering = time.Time{}
				if r.TempC > peakC {
					peak, peakC = r.Time, r.TempC
				}
			case !start.IsZero() && r.TempC <= temp.ColdHoldMaxC-temp.HysteresisC:
				if recovering.IsZero() {
					recovering = r.Time
				}
				if r.Time.Sub(recovering) >= 5*time.Minute {
					return start, recovering, peak, peakC, true
				}
			default:
				recovering = time.Time{}
			}
		}
		return start, time.Time{}, peak, peakC, !start.IsZero()
	}
	// The walk-in incident two nights ago: acknowledged, serviced, resolved.
	walk := bySlug["walk-in"]
	if aStart, aEnd, _, peakC, ok := excursion(history["walk-in"], walkInFaultAt(now)); ok && !aEnd.IsZero() {
		notified := aStart.Add(30 * time.Minute)
		acked := notified.Add(9 * time.Minute)
		if err := st.InsertAlert(ctx, &model.Alert{UnitID: &walk.ID, Kind: model.AlertHigh, Severity: model.SevCritical, StartedAt: aStart, ResolvedAt: &aEnd,
			AckedAt: &acked, AckedBy: "RM", PeakC: f(peakC), LastNotifiedAt: &notified, NotifyCount: 1, Action: "service",
			Detail: "Evaporator iced over. Manual defrost; food probed at 40°F, kept. Tech booked."}); err != nil {
			return err
		}
	}
	// The prep cooler alarm that is open right now.
	prep := bySlug["prep-cooler"]
	if pStart, _, _, peakC, ok := excursion(history["prep-cooler"], now.Add(-45*time.Minute)); ok {
		if err := st.InsertAlert(ctx, &model.Alert{UnitID: &prep.ID, Kind: model.AlertHigh, Severity: model.SevCritical, StartedAt: pStart, PeakC: f(peakC), LastNotifiedAt: &now, NotifyCount: 1}); err != nil {
			return err
		}
	}

	// Hot-holding checks on the steam table, every two hours of service.
	steam := bySlug["steam-table"]
	staff := []string{"RM", "JL", "Ana", "Wei"}
	for d := 6; d >= 0; d-- {
		for i, h := range []int{10, 12, 14, 16, 18, 20} {
			at := day(d, h, 3+(d*7+i*11)%17)
			if !at.Before(now.Add(-2*time.Hour - 10*time.Minute)) {
				continue
			}
			v := 141 + float64((d*5+i*3)%12)
			c := &model.Check{UnitID: &steam.ID, Item: "Steam table", Kind: model.CheckHotHold, Time: at, TempC: temp.FtoC(v), MinC: steam.MinC, OK: true, Staff: staff[(d+i)%4]}
			if d == 3 && h == 14 {
				c.TempC, c.OK, c.Action, c.Item = temp.FtoC(128.4), false, "reheat", "Rice, well 3"
				c.Note = "Lid left off; reheated to 168°F"
			}
			if err := st.InsertCheck(ctx, c); err != nil {
				return err
			}
		}
		if d%2 == 0 {
			if err := st.InsertCheck(ctx, &model.Check{Item: "Delivery: chicken thighs", Kind: model.CheckReceiving, Time: day(d, 8, 40), TempC: temp.FtoC(37.8), MaxC: f(temp.ColdHoldMaxC), OK: true, Staff: "RM"}); err != nil {
				return err
			}
		}
	}

	// Cooling batches.
	type pt struct {
		after time.Duration
		f     float64
		staff string
	}
	batch := func(item string, at time.Time, status string, failStage int, action, note string, pts []pt) (*model.Batch, error) {
		b := &model.Batch{Item: item, Profile: model.ProfileCooked, StartedAt: at, StartTempC: temp.FtoC(pts[0].f), Staff: pts[0].staff, Status: status, FailStage: failStage, Action: action, Note: note}
		for _, p := range pts {
			t := at.Add(p.after)
			if b.Stage1At == nil && p.f <= 70 && p.after <= 2*time.Hour {
				b.Stage1At = &t
			}
			if b.Stage2At == nil && p.f <= 41 && p.after <= 6*time.Hour {
				b.Stage2At = &t
			}
		}
		switch status {
		case model.BatchPassed:
			b.EndedAt = b.Stage2At
		case model.BatchFailed:
			end := at.Add(2 * time.Hour)
			b.EndedAt = &end
		}
		if err := st.InsertBatch(ctx, b); err != nil {
			return nil, err
		}
		for _, p := range pts {
			if err := st.InsertCoolingPoint(ctx, &model.CoolingPoint{BatchID: b.ID, Time: at.Add(p.after), TempC: temp.FtoC(p.f), Staff: p.staff, Source: "manual"}); err != nil {
				return nil, err
			}
		}
		return b, nil
	}
	good := func(item string, at time.Time, who string, v int) error {
		m := func(min int) time.Duration { return time.Duration(min+v*3) * time.Minute }
		_, err := batch(item, at, model.BatchPassed, 0, "", "", []pt{
			{0, 156 + float64(v), who}, {m(40), 108 - float64(v), who}, {m(85), 67 - float64(v%3), who},
			{m(170), 53 - float64(v), "Wei"}, {m(245), 40.5 - float64(v%2), "Wei"},
		})
		return err
	}
	for i, b := range []struct {
		d    int
		item string
		h, m int
	}{{6, "Red chile pork", 14, 50}, {5, "Chili verde", 15, 20}, {3, "Rice", 13, 40}, {2, "Pinto beans", 15, 5}, {1, "Carnitas", 14, 25}} {
		if err := good(b.item, day(b.d, b.h, b.m), staff[b.d%4], i); err != nil {
			return err
		}
	}
	failed, err := batch("Black beans", day(4, 14, 30), model.BatchFailed, 1, "reheat_restart", "", []pt{
		{0, 162, "JL"}, {50 * time.Minute, 121, "JL"}, {115 * time.Minute, 78, "JL"},
	})
	if err != nil {
		return err
	}
	resolvedAt := failed.EndedAt.Add(6 * time.Minute)
	if err := st.InsertAlert(ctx, &model.Alert{BatchID: &failed.ID, Kind: model.AlertCooling, Severity: model.SevCritical, StartedAt: *failed.EndedAt, ResolvedAt: &resolvedAt, AckedAt: &resolvedAt, AckedBy: "JL", Action: "reheat_restart", Detail: "Black beans", PeakC: f(temp.FtoC(78))}); err != nil {
		return err
	}
	if _, err := batch("Black beans", day(4, 16, 40), model.BatchPassed, 0, "", "Restarted after reheating to 171°F; split into 2-inch pans", []pt{
		{0, 171, "JL"}, {40 * time.Minute, 98, "JL"}, {80 * time.Minute, 64, "Ana"}, {3*time.Hour + 30*time.Minute, 39, "Wei"},
	}); err != nil {
		return err
	}
	// In progress now: pozole, started 50 minutes ago.
	if _, err := batch("Pozole", now.Add(-50*time.Minute), model.BatchActive, 0, "", "", []pt{
		{0, 163, "Ana"}, {25 * time.Minute, 131, "Ana"}, {48 * time.Minute, 112, "Ana"},
	}); err != nil {
		return err
	}
	s, _ := json.Marshal(map[string]any{"name": "Rosa's Taqueria (demo)", "temp_unit": "F", "language": "en", "hours": "06:00-23:00", "staff": staff})
	return st.SetSetting(ctx, "kitchen", string(s))
}
