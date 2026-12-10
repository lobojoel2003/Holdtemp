// SPDX-License-Identifier: AGPL-3.0-or-later

package demo

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/hub"
	"github.com/lobojoel2003/holdtemp/internal/model"
	"github.com/lobojoel2003/holdtemp/internal/store"
)

func TestSeedBuildsAConsistentWeek(t *testing.T) {
	ctx := context.Background()
	cfg := Config("127.0.0.1:0")
	cfg.Database.DSN = filepath.Join(t.TempDir(), "demo.db")
	cfg.Kitchen.Timezone = "UTC"
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(ctx, "sqlite", cfg.Database.DSN)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC)
	if _, err := hub.New(ctx, hub.Options{Config: cfg, Store: st, Logger: log, Now: func() time.Time { return now }}); err != nil {
		t.Fatal(err)
	}
	if err := Seed(ctx, st, now); err != nil {
		t.Fatal(err)
	}
	h, err := hub.New(ctx, hub.Options{Config: cfg, Store: st, Logger: log, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	states := map[string]string{}
	for _, u := range h.Units() {
		states[u.Slug] = u.State
	}
	if states["prep-cooler"] != hub.StateAlarm || states["walk-in"] != hub.StateOK || states["steam-table"] != hub.StateDue {
		t.Fatalf("states %v", states)
	}
	if len(h.ActiveBatches()) != 1 {
		t.Fatalf("active batches %d", len(h.ActiveBatches()))
	}
	alerts, _ := st.ListAlerts(ctx, now.AddDate(0, 0, -7), now)
	kinds := map[string]int{}
	for _, a := range alerts {
		kinds[a.Kind]++
		if a.Kind == model.AlertHigh && a.ResolvedAt != nil && !a.ResolvedAt.After(a.StartedAt) {
			t.Fatalf("alert ends before it starts: %+v", a)
		}
	}
	if kinds[model.AlertHigh] != 2 || kinds[model.AlertCooling] != 1 {
		t.Fatalf("alerts %v", kinds)
	}
	if len(Sensors(now)) != 4 {
		t.Fatal("sensors")
	}
}
