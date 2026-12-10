// SPDX-License-Identifier: AGPL-3.0-or-later

// Package hub is the core of Holdtemp: it takes readings from every source,
// stores them, watches each unit's limits, runs the cooling wizard, nudges
// the shift and raises alarms.
package hub

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/config"
	"github.com/lobojoel2003/holdtemp/internal/i18n"
	"github.com/lobojoel2003/holdtemp/internal/model"
	"github.com/lobojoel2003/holdtemp/internal/notify"
	"github.com/lobojoel2003/holdtemp/internal/store"
)

// Notifier is the part of notify.Dispatcher the hub uses.
type Notifier interface {
	Notify(m notify.Message)
}

// Hub is the running service.
type Hub struct {
	cfg    *config.Config
	store  *store.Store
	notify Notifier
	bus    *Bus
	log    *slog.Logger
	now    func() time.Time

	mu         sync.Mutex
	kitchen    config.Kitchen
	units      []*model.Unit          // active units, display order
	unitByID   map[int64]*model.Unit  // active units
	bySensor   map[string]*model.Unit // sensor id → active unit
	sensors    map[string]*sensorState
	open       map[string]*model.Alert // open alerts by key
	pending    map[int64]time.Time     // unit → out of range since (no alarm yet)
	recovering map[int64]time.Time     // unit → back in range since (alarm open)
	batches    map[int64]*model.Batch  // active cooling batches
	lastCheck  map[int64]*model.Check  // newest check per unit
	dueSent    map[int64]time.Time     // unit → when a check-due nudge was sent
	lastPrune  time.Time
}

type sensorState struct {
	rec        model.Sensor
	live       *model.Reading
	lastStored time.Time
	lastEvent  time.Time
}

// Options configure a Hub.
type Options struct {
	Config   *config.Config
	Store    *store.Store
	Notifier Notifier
	Logger   *slog.Logger
	Now      func() time.Time // for tests; default time.Now
}

// New loads state from the store and seeds units from the configuration.
func New(ctx context.Context, o Options) (*Hub, error) {
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Notifier == nil {
		o.Notifier = nopNotifier{}
	}
	h := &Hub{
		cfg:        o.Config,
		store:      o.Store,
		notify:     o.Notifier,
		bus:        NewBus(),
		log:        o.Logger,
		now:        o.Now,
		kitchen:    o.Config.Kitchen,
		sensors:    map[string]*sensorState{},
		open:       map[string]*model.Alert{},
		pending:    map[int64]time.Time{},
		recovering: map[int64]time.Time{},
		batches:    map[int64]*model.Batch{},
		dueSent:    map[int64]time.Time{},
	}
	if err := h.loadSettings(ctx); err != nil {
		return nil, fmt.Errorf("settings: %w", err)
	}
	if err := h.seedUnits(ctx); err != nil {
		return nil, fmt.Errorf("seeding units: %w", err)
	}
	if err := h.reloadUnits(ctx); err != nil {
		return nil, err
	}
	sensors, err := h.store.ListSensors(ctx)
	if err != nil {
		return nil, err
	}
	for _, s := range sensors {
		h.sensors[s.ID] = &sensorState{rec: *s, lastStored: s.LastSeen}
	}
	alerts, err := h.store.OpenAlerts(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range alerts {
		h.open[alertKey(a)] = a
	}
	batches, err := h.store.ListBatches(ctx, true, time.Time{}, time.Time{})
	if err != nil {
		return nil, err
	}
	for _, b := range batches {
		h.batches[b.ID] = b
	}
	if h.lastCheck, err = h.store.LastChecks(ctx); err != nil {
		return nil, err
	}
	return h, nil
}

type nopNotifier struct{}

func (nopNotifier) Notify(notify.Message) {}

// Bus returns the event bus that the web server and MQTT bridge listen on.
func (h *Hub) Bus() *Bus { return h.bus }

// Store returns the underlying store.
func (h *Hub) Store() *store.Store { return h.store }

// Config returns the static configuration.
func (h *Hub) Config() *config.Config { return h.cfg }

// Now returns the hub's clock.
func (h *Hub) Now() time.Time { return h.now() }

// Kitchen returns the effective kitchen settings (config plus app edits).
func (h *Hub) Kitchen() config.Kitchen {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.kitchen
}

// Run performs periodic work (offline detection, cooling deadlines,
// reminders, repeats, summaries, pruning) until ctx is done.
func (h *Hub) Run(ctx context.Context) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	h.Tick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			h.Tick(ctx)
		}
	}
}

// Tick runs one round of periodic work. Exported for tests.
func (h *Hub) Tick(ctx context.Context) {
	now := h.now()
	h.mu.Lock()
	h.checkOffline(ctx, now)
	h.coolingTick(ctx, now)
	h.checksDue(ctx, now)
	h.repeatAlerts(ctx, now)
	h.mu.Unlock()
	h.dailySummary(ctx, now)
	h.prune(ctx, now)
}

// Ingest takes one reading from any source.
func (h *Hub) Ingest(ctx context.Context, r model.Reading) {
	if r.SensorID == "" || math.IsNaN(r.TempC) || math.IsInf(r.TempC, 0) || r.TempC < -100 || r.TempC > 300 {
		return
	}
	now := h.now()
	if r.Time.IsZero() || r.Time.After(now.Add(time.Minute)) {
		r.Time = now
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	st := h.sensors[r.SensorID]
	if st == nil {
		st = &sensorState{rec: model.Sensor{ID: r.SensorID, Model: r.Model, Source: r.Source, FirstSeen: r.Time}}
		h.sensors[r.SensorID] = st
		h.log.Info("new sensor", "id", r.SensorID, "model", r.Model, "source", r.Source)
	} else if st.live != nil && r.Time.Before(st.live.Time) {
		return // out of order
	}
	isNew := st.rec.LastSeen.IsZero()
	r.TempC += st.rec.OffsetC
	st.live = &r
	t, hu := r.TempC, r.Humidity
	st.rec.LastSeen, st.rec.LastTempC, st.rec.Humidity = r.Time, &t, hu
	if r.Model != "" {
		st.rec.Model = r.Model
	}
	st.rec.Source, st.rec.BatteryMV, st.rec.BatteryPct, st.rec.RSSI = r.Source, r.BatteryMV, r.BatteryPct, r.RSSI

	u := h.bySensor[r.SensorID]
	if st.rec.Ignored {
		u = nil
	}
	if isNew || r.Time.Sub(st.lastStored) >= h.cfg.Sensors.StoreEvery {
		st.lastStored = r.Time
		rec := st.rec
		if err := h.store.SaveSensorSeen(ctx, &rec); err != nil {
			h.log.Error("saving sensor", "err", err)
		}
		if !st.rec.Ignored {
			var unitID *int64
			if u != nil {
				unitID = &u.ID
			}
			if err := h.store.InsertReading(ctx, unitID, &r); err != nil {
				h.log.Error("saving reading", "err", err)
			}
		}
		if isNew {
			h.bus.Publish(Event{Type: "sensor", Data: st.rec})
		}
	}
	if st.rec.Ignored {
		return
	}
	if u != nil {
		h.evaluateUnit(ctx, u, &r)
		h.evaluateBattery(ctx, u, &st.rec)
		if a := h.open[unitKey(u.ID, "offline")]; a != nil {
			h.resolve(ctx, a, r.Time)
			h.send(notify.Message{Event: "recovered", Title: "alert.online.title", Body: "alert.online.body", Args: i18n.Args{
				"unit": u.Name, "sensor": h.sensorName(r.SensorID), "end": r.Time, "duration": r.Time.Sub(a.StartedAt),
			}, URL: h.link("")})
		}
	}
	for _, b := range h.batches {
		if b.SensorID == r.SensorID {
			h.coolingSensorReading(ctx, b, &r)
		}
	}
	if r.Time.Sub(st.lastEvent) >= 2*time.Second {
		st.lastEvent = r.Time
		ev := ReadingEvent{SensorID: r.SensorID, Time: r.Time, TempC: r.TempC, Humidity: r.Humidity, BatteryMV: r.BatteryMV, BatteryPct: r.BatteryPct}
		if u != nil {
			ev.UnitID, ev.UnitSlug, ev.State = &u.ID, u.Slug, h.unitStateLocked(u, now)
		}
		h.bus.Publish(Event{Type: "reading", Data: ev})
	}
}

// ReadingEvent is published for live readings.
type ReadingEvent struct {
	SensorID   string    `json:"sensor_id"`
	UnitID     *int64    `json:"unit_id,omitempty"`
	UnitSlug   string    `json:"unit_slug,omitempty"`
	State      string    `json:"state,omitempty"`
	Time       time.Time `json:"ts"`
	TempC      float64   `json:"temp_c"`
	Humidity   *float64  `json:"humidity,omitempty"`
	BatteryMV  int       `json:"battery_mv,omitempty"`
	BatteryPct int       `json:"battery_pct,omitempty"`
}

func (h *Hub) sensorName(id string) string {
	if st := h.sensors[id]; st != nil && st.rec.Label != "" {
		return st.rec.Label
	}
	return id
}

// send notifies the channels and the open apps.
func (h *Hub) send(m notify.Message) {
	h.notify.Notify(m)
	h.bus.Publish(Event{Type: "notice", Data: map[string]any{"event": m.Event, "texts": notify.RenderAll(m, h.kitchen.Location(), h.now())}})
}

func (h *Hub) link(fragment string) string {
	if h.cfg.HTTP.BaseURL == "" {
		return ""
	}
	return h.cfg.HTTP.BaseURL + "/#/" + fragment
}

// ValidationError is returned for bad input; the API maps it to HTTP 400.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func invalid(format string, a ...any) error {
	return &ValidationError{Msg: fmt.Sprintf(format, a...)}
}

// IsValidation reports whether err is a ValidationError.
func IsValidation(err error) bool {
	var v *ValidationError
	return errors.As(err, &v)
}

// ErrNotFound is returned for unknown records.
var ErrNotFound = store.ErrNotFound
