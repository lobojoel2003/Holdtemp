// SPDX-License-Identifier: AGPL-3.0-or-later

package hub

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/lobojoel2003/holdtemp/drivers"
	"github.com/lobojoel2003/holdtemp/internal/config"
	"github.com/lobojoel2003/holdtemp/internal/model"
	"github.com/lobojoel2003/holdtemp/internal/store"
	"github.com/lobojoel2003/holdtemp/internal/temp"
)

// reloadUnits refreshes the unit caches from the store. Callers hold h.mu
// (or are in New).
func (h *Hub) reloadUnits(ctx context.Context) error {
	units, err := h.store.ListUnits(ctx, false)
	if err != nil {
		return err
	}
	h.units = units
	h.unitByID = map[int64]*model.Unit{}
	h.bySensor = map[string]*model.Unit{}
	for _, u := range units {
		h.unitByID[u.ID] = u
		if u.SensorID != "" {
			h.bySensor[u.SensorID] = u
		}
	}
	return nil
}

// seedUnits creates or updates units listed in the config file. A unit is
// only overwritten when its config entry changed since the last start, so
// edits made in the app survive restarts.
func (h *Hub) seedUnits(ctx context.Context) error {
	settings, err := h.store.Settings(ctx)
	if err != nil {
		return err
	}
	existingUnits, err := h.store.ListUnits(ctx, false)
	if err != nil {
		return err
	}
	sensorOwner := map[string]string{} // sensor id → unit slug
	for _, u := range existingUnits {
		if u.SensorID != "" {
			sensorOwner[u.SensorID] = u.Slug
		}
	}
	for i, cu := range h.cfg.Units {
		sum := sha256.Sum256([]byte(fmt.Sprintf("%+v", cu)))
		hash := hex.EncodeToString(sum[:8])
		key := "seed." + cu.Slug
		existing, err := h.store.GetUnitBySlug(ctx, cu.Slug)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		if existing != nil && settings[key] == hash {
			continue
		}
		in := UnitInput{Slug: cu.Slug, Name: cu.Name, Kind: cu.Kind, SensorID: cu.Sensor, Position: &i}
		if in.Kind == "" {
			in.Kind = model.KindOther
		}
		if cu.Min != "" {
			v, _ := temp.Parse(cu.Min)
			in.MinC = &v
		}
		if cu.Max != "" {
			v, _ := temp.Parse(cu.Max)
			in.MaxC = &v
		}
		if cu.Min == "" && cu.Max == "" {
			in.MinC, in.MaxC = model.DefaultLimits(in.Kind)
		}
		d := cu.AlertDelay
		if d == 0 {
			d = model.DefaultAlertDelay(in.Kind)
		}
		in.AlertDelay = int64(d / time.Second)
		in.CheckEvery = int64(cu.CheckEvery / time.Second)
		u, err := in.build(existing)
		if err != nil {
			return fmt.Errorf("unit %q: %w", cu.Slug, err)
		}
		if owner, ok := sensorOwner[u.SensorID]; ok && u.SensorID != "" && owner != u.Slug {
			h.log.Error("sensor already used by another unit; seeding without it", "unit", u.Slug, "sensor", u.SensorID, "used_by", owner)
			u.SensorID = ""
		}
		if existing != nil && existing.SensorID != "" && sensorOwner[existing.SensorID] == existing.Slug {
			delete(sensorOwner, existing.SensorID)
		}
		if u.SensorID != "" {
			sensorOwner[u.SensorID] = u.Slug
		}
		now := h.now()
		if existing == nil {
			err = h.store.CreateUnit(ctx, u, now)
		} else {
			u.Archived = false
			err = h.store.UpdateUnit(ctx, u, now)
		}
		if err != nil {
			return fmt.Errorf("unit %q: %w", cu.Slug, err)
		}
		if err := h.store.SetSetting(ctx, key, hash); err != nil {
			return err
		}
	}
	return nil
}

// UnitInput creates or edits a unit. Temperatures are °C.
type UnitInput struct {
	Slug       string   `json:"slug"`
	Name       string   `json:"name"`
	Kind       string   `json:"kind"`
	SensorID   string   `json:"sensor_id"`
	MinC       *float64 `json:"min_c"`
	MaxC       *float64 `json:"max_c"`
	AlertDelay int64    `json:"alert_delay_s"`
	CheckEvery int64    `json:"check_every_s"`
	Position   *int     `json:"position"`
}

func (in UnitInput) build(existing *model.Unit) (*model.Unit, error) {
	u := &model.Unit{}
	if existing != nil {
		c := *existing
		u = &c
	}
	u.Name = strings.TrimSpace(in.Name)
	u.Kind = in.Kind
	u.SensorID = drivers.NormalizeMAC(in.SensorID)
	u.MinC, u.MaxC = in.MinC, in.MaxC
	u.AlertDelay, u.CheckEvery = in.AlertDelay, in.CheckEvery
	if in.Position != nil {
		u.Position = *in.Position
	}
	if s := strings.TrimSpace(in.Slug); s != "" {
		u.Slug = s
	}
	if u.Slug == "" {
		u.Slug = Slugify(u.Name)
	}
	switch {
	case u.Name == "" || len(u.Name) > 60:
		return nil, invalid("name must be 1–60 characters")
	case !validKind(u.Kind):
		return nil, invalid("kind must be one of %v", config.UnitKinds)
	case !validSlug(u.Slug):
		return nil, invalid("slug may only use a-z, 0-9 and dashes")
	case u.MinC != nil && u.MaxC != nil && *u.MinC >= *u.MaxC:
		return nil, invalid("the low limit must be below the high limit")
	case outOfRange(u.MinC) || outOfRange(u.MaxC):
		return nil, invalid("limits must be between -60 and 120 °C")
	case u.AlertDelay < 0 || u.AlertDelay > 24*3600:
		return nil, invalid("alarm delay must be between 0 and 24 hours")
	case u.CheckEvery != 0 && (u.CheckEvery < 15*60 || u.CheckEvery > 24*3600):
		return nil, invalid("check reminders must be every 15 minutes to 24 hours, or off")
	case len(u.SensorID) > 128:
		return nil, invalid("sensor id is too long")
	case u.Position < 0 || u.Position > 10000:
		return nil, invalid("position must be between 0 and 10000")
	}
	return u, nil
}

func outOfRange(f *float64) bool { return f != nil && (*f < -60 || *f > 120) }

func validKind(k string) bool {
	for _, v := range config.UnitKinds {
		if v == k {
			return true
		}
	}
	return false
}

func validSlug(s string) bool {
	if s == "" || len(s) > 60 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

// Slugify makes a URL-safe identifier from a name. Names with no Latin
// letters or digits (for example in Chinese) get a generic "unit" slug.
func Slugify(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case unicode.IsSpace(r) || r == '-' || r == '_' || r == '/' || r == '(' || r == ')':
			if b.Len() > 0 && !dash {
				b.WriteByte('-')
				dash = true
			}
		default:
			if folded, ok := fold[r]; ok {
				b.WriteRune(folded)
				dash = false
			}
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		s = "unit"
	}
	if len(s) > 50 {
		s = strings.Trim(s[:50], "-")
	}
	return s
}

var fold = map[rune]rune{'á': 'a', 'é': 'e', 'í': 'i', 'ó': 'o', 'ú': 'u', 'ü': 'u', 'ñ': 'n', 'à': 'a', 'è': 'e', 'ç': 'c'}

func (h *Hub) uniqueSlug(ctx context.Context, slug string, selfID int64) (string, error) {
	base := slug
	for i := 2; ; i++ {
		u, err := h.store.GetUnitBySlug(ctx, slug)
		if errors.Is(err, store.ErrNotFound) || (err == nil && u.ID == selfID) {
			return slug, nil
		}
		if err != nil {
			return "", err
		}
		slug = fmt.Sprintf("%s-%d", base, i)
	}
}

func (h *Hub) checkSensorFree(sensorID string, selfID int64) error {
	if sensorID == "" {
		return nil
	}
	if u := h.bySensor[sensorID]; u != nil && u.ID != selfID {
		return invalid("sensor %s is already used by %q", sensorID, u.Name)
	}
	return nil
}

// CreateUnit adds a unit.
func (h *Hub) CreateUnit(ctx context.Context, in UnitInput) (*model.Unit, error) {
	u, err := in.build(nil)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.checkSensorFree(u.SensorID, 0); err != nil {
		return nil, err
	}
	if in.Position == nil {
		u.Position = len(h.units)
	}
	if u.Slug, err = h.uniqueSlug(ctx, u.Slug, 0); err != nil {
		return nil, err
	}
	if err := h.store.CreateUnit(ctx, u, h.now()); err != nil {
		return nil, err
	}
	h.watchSensor(ctx, u.SensorID)
	return u, h.unitsChanged(ctx)
}

// UpdateUnit edits a unit.
func (h *Hub) UpdateUnit(ctx context.Context, id int64, in UnitInput) (*model.Unit, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	existing, err := h.store.GetUnit(ctx, id)
	if err != nil {
		return nil, err
	}
	u, err := in.build(existing)
	if err != nil {
		return nil, err
	}
	if err := h.checkSensorFree(u.SensorID, id); err != nil {
		return nil, err
	}
	if u.Slug != existing.Slug {
		if u.Slug, err = h.uniqueSlug(ctx, u.Slug, id); err != nil {
			return nil, err
		}
	}
	now := h.now()
	if err := h.store.UpdateUnit(ctx, u, now); err != nil {
		return nil, err
	}
	h.watchSensor(ctx, u.SensorID)
	if u.SensorID != existing.SensorID || !sameLimit(u.MinC, existing.MinC) || !sameLimit(u.MaxC, existing.MaxC) {
		h.resetUnitState(ctx, u, now, u.SensorID != existing.SensorID)
	}
	return u, h.unitsChanged(ctx)
}

func sameLimit(a, b *float64) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// resetUnitState clears alarm state that no longer applies after an edit.
// A temperature alarm stays open when the sensor is unchanged and its
// latest reading is still out of range under the new limits.
func (h *Hub) resetUnitState(ctx context.Context, u *model.Unit, now time.Time, sensorChanged bool) {
	h.clearPending(u.ID)
	delete(h.recovering, u.ID)
	if a := h.open[unitKey(u.ID, model.AlertHigh)]; a != nil {
		still := false
		if st := h.sensors[u.SensorID]; !sensorChanged && !u.Archived && st != nil && st.live != nil {
			out, kind := u.Excursion(st.live.TempC)
			still = out && kind == a.Kind
		}
		if !still {
			if a.Detail == "" {
				a.Detail = "unit settings changed"
			}
			h.resolve(ctx, a, now)
		}
	}
	if sensorChanged {
		for _, k := range []string{model.AlertOffline, model.AlertBattery} {
			if a := h.open[unitKey(u.ID, k)]; a != nil {
				a.Detail = "sensor changed"
				h.resolve(ctx, a, now)
			}
		}
	}
}

// watchSensor makes sure a sensor assigned to a unit is not ignored.
func (h *Hub) watchSensor(ctx context.Context, id string) {
	st := h.sensors[id]
	if id == "" || st == nil || !st.rec.Ignored {
		return
	}
	if err := h.store.UpdateSensorSettings(ctx, id, st.rec.Label, st.rec.OffsetC, false); err != nil {
		h.log.Error("un-ignoring sensor", "sensor", id, "err", err)
		return
	}
	st.rec.Ignored = false
}

// ArchiveUnit hides a unit; its history stays in reports.
func (h *Hub) ArchiveUnit(ctx context.Context, id int64) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	u, err := h.store.GetUnit(ctx, id)
	if err != nil {
		return err
	}
	u.Archived = true
	u.SensorID = ""
	now := h.now()
	if err := h.store.UpdateUnit(ctx, u, now); err != nil {
		return err
	}
	h.resetUnitState(ctx, u, now, true)
	return h.unitsChanged(ctx)
}

func (h *Hub) unitsChanged(ctx context.Context) error {
	if err := h.reloadUnits(ctx); err != nil {
		return err
	}
	h.bus.Publish(Event{Type: "units"})
	return nil
}

// Unit states shown in the app.
const (
	StateOK      = "ok"      // in range
	StatePending = "pending" // out of range, inside the alarm delay
	StateAlarm   = "alarm"   // open temperature alarm
	StateOffline = "offline" // sensor quiet
	StateDue     = "due"     // manual check due
	StateManual  = "manual"  // no sensor, nothing due
	StateWaiting = "waiting" // sensor assigned, no reading yet
)

// UnitView is a unit with its live state.
type UnitView struct {
	*model.Unit
	State        string         `json:"state"`
	TempC        *float64       `json:"temp_c"`
	Humidity     *float64       `json:"humidity"`
	LastSeen     *time.Time     `json:"last_seen"`
	BatteryMV    int            `json:"battery_mv"`
	BatteryPct   int            `json:"battery_pct"`
	LowBattery   bool           `json:"low_battery"`
	SensorModel  string         `json:"sensor_model"`
	PendingSince *time.Time     `json:"pending_since"`
	Alerts       []*model.Alert `json:"alerts"`
	LastCheck    *model.Check   `json:"last_check"`
	CheckDueAt   *time.Time     `json:"check_due_at"`
}

// Units returns every active unit with its live state.
func (h *Hub) Units() []UnitView {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	out := make([]UnitView, 0, len(h.units))
	for _, u := range h.units {
		c := *u
		v := UnitView{Unit: &c, Alerts: []*model.Alert{}}
		if st := h.sensors[u.SensorID]; u.SensorID != "" && st != nil {
			v.SensorModel = st.rec.Model
			if !st.rec.LastSeen.IsZero() {
				ls := st.rec.LastSeen
				v.LastSeen = &ls
				v.TempC, v.Humidity = st.rec.LastTempC, st.rec.Humidity
				v.BatteryMV, v.BatteryPct = st.rec.BatteryMV, st.rec.BatteryPct
				v.LowBattery = h.lowBattery(&st.rec, false)
			}
		}
		if p, ok := h.pending[u.ID]; ok {
			v.PendingSince = &p
		}
		for _, kind := range []string{model.AlertHigh, model.AlertOffline, model.AlertBattery} {
			if a := h.open[unitKey(u.ID, kind)]; a != nil {
				ac := *a
				v.Alerts = append(v.Alerts, &ac)
			}
		}
		if lc := h.lastCheck[u.ID]; lc != nil {
			cc := *lc
			v.LastCheck = &cc
		}
		if due, ok := h.checkDueAt(u, now); ok {
			v.CheckDueAt = &due
		}
		v.State = h.unitStateLocked(u, now)
		out = append(out, v)
	}
	return out
}

func (h *Hub) unitStateLocked(u *model.Unit, now time.Time) string {
	if h.open[unitKey(u.ID, model.AlertHigh)] != nil {
		return StateAlarm
	}
	if h.open[unitKey(u.ID, model.AlertOffline)] != nil {
		return StateOffline
	}
	if _, ok := h.pending[u.ID]; ok {
		return StatePending
	}
	if due, ok := h.checkDueAt(u, now); ok && !now.Before(due) && h.kitchen.OpenAt(now) {
		return StateDue
	}
	if u.SensorID == "" {
		return StateManual
	}
	if st := h.sensors[u.SensorID]; st == nil || st.rec.LastSeen.IsZero() {
		return StateWaiting
	}
	return StateOK
}

// SensorView is a sensor with the unit it is assigned to.
type SensorView struct {
	*model.Sensor
	UnitID   *int64 `json:"unit_id"`
	UnitName string `json:"unit_name"`
}

// Sensors returns every known sensor, most recently seen first.
func (h *Hub) Sensors() []SensorView {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]SensorView, 0, len(h.sensors))
	for _, st := range h.sensors {
		c := st.rec
		v := SensorView{Sensor: &c}
		if u := h.bySensor[c.ID]; u != nil {
			v.UnitID, v.UnitName = &u.ID, u.Name
		}
		out = append(out, v)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].LastSeen.After(out[j-1].LastSeen); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// UpdateSensor sets a sensor's label, calibration offset and ignored flag.
func (h *Hub) UpdateSensor(ctx context.Context, id, label string, offsetC float64, ignored bool) (*model.Sensor, error) {
	label = strings.TrimSpace(label)
	if len(label) > 60 {
		return nil, invalid("label is too long")
	}
	if offsetC < -10 || offsetC > 10 {
		return nil, invalid("calibration offset must be within ±10 °C")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	st := h.sensors[id]
	if st == nil {
		return nil, ErrNotFound
	}
	if u := h.bySensor[id]; ignored && u != nil {
		return nil, invalid("sensor %s is assigned to %q; remove it from the unit before ignoring it", id, u.Name)
	}
	if err := h.store.UpdateSensorSettings(ctx, id, label, offsetC, ignored); err != nil {
		return nil, err
	}
	st.rec.Label, st.rec.OffsetC, st.rec.Ignored = label, offsetC, ignored
	c := st.rec
	h.bus.Publish(Event{Type: "sensor", Data: c})
	return &c, nil
}
