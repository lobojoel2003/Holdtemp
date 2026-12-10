// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/model"
)

// openTest opens SQLite in a temp dir, or PostgreSQL when
// HOLDTEMP_TEST_POSTGRES holds a DSN (CI runs both).
func openTest(t *testing.T) *Store {
	t.Helper()
	ctx := context.Background()
	if dsn := os.Getenv("HOLDTEMP_TEST_POSTGRES"); dsn != "" {
		s, err := Open(ctx, "postgres", dsn)
		if err != nil {
			t.Fatal(err)
		}
		for _, tbl := range []string{"cooling_points", "cooling_batches", "readings", "checks", "alerts", "sensors", "units", "settings"} {
			if _, err := s.exec(ctx, "DELETE FROM "+tbl); err != nil {
				t.Fatal(err)
			}
		}
		t.Cleanup(func() { s.Close() })
		return s
	}
	s, err := Open(ctx, "sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func f(v float64) *float64 { return &v }

func TestMigrateIdempotent(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		s, err := Open(ctx, "sqlite", filepath.Join(dir, "x.db"))
		if err != nil {
			t.Fatal(err)
		}
		v, err := s.SchemaVersion(ctx)
		if err != nil || v != len(migrations) {
			t.Fatalf("version = %d, %v", v, err)
		}
		s.Close()
	}
	s, err := Open(ctx, "sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
}

func TestUnitsAndReadings(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	now := time.UnixMilli(1_765_000_000_000)

	u := &model.Unit{Slug: "walk-in", Name: "Walk-in", Kind: model.KindCooler, SensorID: "AA", MaxC: f(5), AlertDelay: 1800}
	if err := s.CreateUnit(ctx, u, now); err != nil {
		t.Fatal(err)
	}
	if u.ID == 0 {
		t.Fatal("no id")
	}
	if err := s.CreateUnit(ctx, &model.Unit{Slug: "walk-in", Name: "dup", Kind: "cooler"}, now); err == nil {
		t.Fatal("duplicate slug accepted")
	}
	got, err := s.GetUnitBySlug(ctx, "walk-in")
	if err != nil || got.MaxC == nil || *got.MaxC != 5 || got.MinC != nil {
		t.Fatalf("got %+v, %v", got, err)
	}
	got.Name = "Walk-in cooler"
	got.Archived = true
	if err := s.UpdateUnit(ctx, got, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.ListUnits(ctx, false); len(l) != 0 {
		t.Fatalf("archived unit listed: %d", len(l))
	}
	if l, _ := s.ListUnits(ctx, true); len(l) != 1 || l[0].Name != "Walk-in cooler" {
		t.Fatalf("list = %+v", l)
	}
	if _, err := s.GetUnit(ctx, 9999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}

	var rs []model.Reading
	for i := 0; i < 120; i++ {
		rs = append(rs, model.Reading{SensorID: "AA", Time: now.Add(time.Duration(i) * time.Minute), TempC: float64(i % 10)})
	}
	if err := s.InsertReadings(ctx, &u.ID, rs); err != nil {
		t.Fatal(err)
	}
	pts, err := s.Series(ctx, u.ID, now, now.Add(2*time.Hour), 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) < 4 || len(pts) > 5 {
		t.Fatalf("buckets = %d", len(pts))
	}
	for _, p := range pts {
		if p.Min < 0 || p.Max > 9 || p.Avg < p.Min || p.Avg > p.Max {
			t.Fatalf("bad point %+v", p)
		}
	}
	raw, err := s.Readings(ctx, u.ID, now, now.Add(10*time.Minute))
	if err != nil || len(raw) != 10 {
		t.Fatalf("raw = %d, %v", len(raw), err)
	}
	last, err := s.LastReading(ctx, u.ID)
	if err != nil || !last.Time.Equal(now.Add(119*time.Minute)) {
		t.Fatalf("last = %+v, %v", last, err)
	}
	n, err := s.PruneReadings(ctx, now.Add(60*time.Minute))
	if err != nil || n != 60 {
		t.Fatalf("pruned %d, %v", n, err)
	}
}

func TestSensors(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	now := time.UnixMilli(1_765_000_000_000)
	x := &model.Sensor{ID: "CB:B8", Model: "RuuviTag", Source: "ble", FirstSeen: now, LastSeen: now, LastTempC: f(3.1), BatteryMV: 2900}
	if err := s.SaveSensorSeen(ctx, x); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateSensorSettings(ctx, "CB:B8", "Walk-in tag", -0.4, false); err != nil {
		t.Fatal(err)
	}
	x.LastSeen, x.LastTempC, x.Model = now.Add(time.Minute), f(3.3), ""
	if err := s.SaveSensorSeen(ctx, x); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetSensor(ctx, "CB:B8")
	if err != nil {
		t.Fatal(err)
	}
	if got.Label != "Walk-in tag" || got.OffsetC != -0.4 || got.Model != "RuuviTag" || *got.LastTempC != 3.3 || !got.FirstSeen.Equal(now) {
		t.Fatalf("got %+v", got)
	}
	if err := s.UpdateSensorSettings(ctx, "nope", "", 0, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	if l, _ := s.ListSensors(ctx); len(l) != 1 {
		t.Fatalf("sensors = %d", len(l))
	}
}

func TestChecksBatchesAlertsSettings(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	now := time.UnixMilli(1_765_000_000_000)
	u := &model.Unit{Slug: "steam", Name: "Steam table", Kind: model.KindHotHolding, MinC: f(57.2)}
	if err := s.CreateUnit(ctx, u, now); err != nil {
		t.Fatal(err)
	}
	for i, tc := range []float64{60, 50} {
		c := &model.Check{UnitID: &u.ID, Item: "Rice", Kind: model.CheckHotHold, Time: now.Add(time.Duration(i) * time.Hour), TempC: tc, MinC: u.MinC, OK: tc >= 57.2, Staff: "RM"}
		if err := s.InsertCheck(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	cs, err := s.ListChecks(ctx, now, now.Add(3*time.Hour), &u.ID)
	if err != nil || len(cs) != 2 || cs[0].TempC != 50 || cs[0].OK {
		t.Fatalf("checks = %+v, %v", cs, err)
	}
	lc, err := s.LastChecks(ctx)
	if err != nil || lc[u.ID] == nil || lc[u.ID].TempC != 50 {
		t.Fatalf("last checks = %+v, %v", lc, err)
	}

	b := &model.Batch{Item: "Chili", Profile: model.ProfileCooked, StartedAt: now, StartTempC: 60, Status: model.BatchActive, Staff: "JL"}
	if err := s.InsertBatch(ctx, b); err != nil {
		t.Fatal(err)
	}
	for i, tc := range []float64{60, 40, 20} {
		if err := s.InsertCoolingPoint(ctx, &model.CoolingPoint{BatchID: b.ID, Time: now.Add(time.Duration(i) * time.Hour), TempC: tc, Source: "manual"}); err != nil {
			t.Fatal(err)
		}
	}
	at := now.Add(2 * time.Hour)
	b.Stage1At, b.Warned = &at, 1
	if err := s.UpdateBatch(ctx, b); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetBatch(ctx, b.ID)
	if err != nil || got.Stage1At == nil || !got.Stage1At.Equal(at) || got.LastTempC == nil || *got.LastTempC != 20 || got.Warned != 1 {
		t.Fatalf("batch = %+v, %v", got, err)
	}
	active, err := s.ListBatches(ctx, true, time.Time{}, time.Time{})
	if err != nil || len(active) != 1 {
		t.Fatalf("active = %d, %v", len(active), err)
	}
	pts, _ := s.ListCoolingPoints(ctx, b.ID)
	if len(pts) != 3 {
		t.Fatalf("points = %d", len(pts))
	}

	a := &model.Alert{UnitID: &u.ID, Kind: model.AlertLow, Severity: model.SevCritical, StartedAt: now, PeakC: f(50)}
	if err := s.InsertAlert(ctx, a); err != nil {
		t.Fatal(err)
	}
	if open, _ := s.OpenAlerts(ctx); len(open) != 1 {
		t.Fatalf("open = %d", len(open))
	}
	end := now.Add(time.Hour)
	a.ResolvedAt, a.AckedBy = &end, "RM"
	if err := s.UpdateAlert(ctx, a); err != nil {
		t.Fatal(err)
	}
	if open, _ := s.OpenAlerts(ctx); len(open) != 0 {
		t.Fatalf("open = %d", len(open))
	}
	if l, _ := s.ListAlerts(ctx, now.Add(30*time.Minute), now.Add(2*time.Hour)); len(l) != 1 {
		t.Fatalf("overlapping alerts = %d", len(l))
	}
	if l, _ := s.ListAlerts(ctx, now.Add(2*time.Hour), now.Add(3*time.Hour)); len(l) != 0 {
		t.Fatalf("later alerts = %d", len(l))
	}

	if err := s.SetSetting(ctx, "kitchen.name", "A"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting(ctx, "kitchen.name", "B"); err != nil {
		t.Fatal(err)
	}
	if m, _ := s.Settings(ctx); m["kitchen.name"] != "B" {
		t.Fatalf("settings = %v", m)
	}
}

func TestRebind(t *testing.T) {
	s := &Store{dialect: "postgres"}
	if got := s.rebind("a = ? AND b = ?"); got != "a = $1 AND b = $2" {
		t.Fatal(got)
	}
	s.dialect = "sqlite"
	if got := s.rebind("a = ?"); got != "a = ?" {
		t.Fatal(got)
	}
}
