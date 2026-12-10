// SPDX-License-Identifier: AGPL-3.0-or-later

package hub

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/i18n"
	"github.com/lobojoel2003/holdtemp/internal/model"
	"github.com/lobojoel2003/holdtemp/internal/notify"
	"github.com/lobojoel2003/holdtemp/internal/temp"
)

func unitKey(id int64, kind string) string {
	if kind == model.AlertHigh || kind == model.AlertLow {
		kind = "temp"
	}
	return fmt.Sprintf("u%d:%s", id, kind)
}

func batchKey(id int64) string { return fmt.Sprintf("b%d", id) }

func alertKey(a *model.Alert) string {
	if a.BatchID != nil {
		return batchKey(*a.BatchID)
	}
	if a.UnitID != nil {
		return unitKey(*a.UnitID, a.Kind)
	}
	return fmt.Sprintf("a%d", a.ID)
}

// saveAlert stores an alert. An alert whose first insert failed (ID 0)
// is inserted again at its next change, so a passing database error never
// leaves an alarm that can't be acknowledged.
func (h *Hub) saveAlert(ctx context.Context, a *model.Alert) error {
	var err error
	if a.ID == 0 {
		err = h.store.InsertAlert(ctx, a)
	} else {
		err = h.store.UpdateAlert(ctx, a)
	}
	if err != nil {
		h.log.Error("saving alert", "kind", a.Kind, "err", err)
	}
	return err
}

// publishAlert sends a copy: the hub keeps changing the original under h.mu.
func (h *Hub) publishAlert(a *model.Alert) {
	c := *a
	h.bus.Publish(Event{Type: "alert", Data: &c})
}

func (h *Hub) openAlert(ctx context.Context, a *model.Alert) {
	now := h.now()
	a.LastNotifiedAt = &now
	a.NotifyCount = 1
	h.saveAlert(ctx, a)
	h.open[alertKey(a)] = a
	h.log.Warn("alert opened", "kind", a.Kind, "severity", a.Severity, "unit", a.UnitID, "batch", a.BatchID)
	h.publishAlert(a)
}

func (h *Hub) resolve(ctx context.Context, a *model.Alert, at time.Time) {
	a.ResolvedAt = &at
	h.saveAlert(ctx, a)
	delete(h.open, alertKey(a))
	h.log.Info("alert resolved", "kind", a.Kind, "unit", a.UnitID, "batch", a.BatchID)
	h.publishAlert(a)
}

// evaluateUnit applies the alarm delay and hysteresis to one reading.
func (h *Hub) evaluateUnit(ctx context.Context, u *model.Unit, r *model.Reading) {
	key := unitKey(u.ID, model.AlertHigh)
	a := h.open[key]
	out, kind := u.Excursion(r.TempC)
	if out {
		delete(h.recovering, u.ID)
		if a != nil {
			if a.PeakC == nil || worse(a.Kind, r.TempC, *a.PeakC) {
				p := r.TempC
				a.PeakC = &p
				h.saveAlert(ctx, a)
			}
			return
		}
		start, ok := h.pending[u.ID]
		if !ok {
			start = r.Time
			h.pending[u.ID] = start
			h.pendingPeak[u.ID] = r.TempC
		} else if worse(kind, r.TempC, h.pendingPeak[u.ID]) {
			h.pendingPeak[u.ID] = r.TempC
		}
		if r.Time.Sub(start) < time.Duration(u.AlertDelay)*time.Second {
			return
		}
		peak := h.pendingPeak[u.ID]
		h.clearPending(u.ID)
		a = &model.Alert{UnitID: &u.ID, Kind: kind, Severity: model.SevCritical, StartedAt: start, PeakC: &peak}
		h.openAlert(ctx, a)
		h.send(h.tempAlertMessage(u, a, r.TempC, r.Time, false))
		return
	}
	h.clearPending(u.ID)
	if a == nil {
		return
	}
	if !u.Clear(r.TempC) {
		delete(h.recovering, u.ID)
		return
	}
	since, ok := h.recovering[u.ID]
	if !ok {
		h.recovering[u.ID] = r.Time
		since = r.Time
	}
	if r.Time.Sub(since) < h.cfg.Alerts.RecoverAfter {
		return
	}
	delete(h.recovering, u.ID)
	h.resolve(ctx, a, since)
	peak := temp.ColdHoldMaxC
	if a.PeakC != nil {
		peak = *a.PeakC
	}
	h.send(notify.Message{Event: "recovered", Title: "alert.recovered.title", Body: "alert.recovered.body", Args: i18n.Args{
		"unit": u.Name, "temp": i18n.Temp(r.TempC), "start": a.StartedAt, "end": since,
		"duration": since.Sub(a.StartedAt), "peak": i18n.Temp(peak),
	}, URL: h.link("")})
}

// worse reports whether t is further out of range than peak for an alert
// of the given kind (warmer for "high", colder for "low").
func worse(kind string, t, peak float64) bool {
	if kind == model.AlertLow {
		return t < peak
	}
	return t > peak
}

func (h *Hub) clearPending(unitID int64) {
	delete(h.pending, unitID)
	delete(h.pendingPeak, unitID)
}

func (h *Hub) tempAlertMessage(u *model.Unit, a *model.Alert, current float64, now time.Time, reminder bool) notify.Message {
	args := i18n.Args{"unit": u.Name, "temp": i18n.Temp(current), "start": a.StartedAt, "duration": now.Sub(a.StartedAt), "reheat": i18n.Temp(temp.ReheatMinC)}
	m := notify.Message{Event: model.SevCritical, Args: args, Reminder: reminder, URL: h.link("")}
	if a.Kind == model.AlertHigh {
		m.Title, m.Body = "alert.high.title", "alert.high.body"
		args["max"] = i18n.Temp(deref(u.MaxC))
	} else {
		m.Title, m.Body = "alert.low.title", "alert.low.body"
		if u.Kind == model.KindHotHolding {
			m.Body = "alert.lowhot.body"
		}
		args["min"] = i18n.Temp(deref(u.MinC))
	}
	return m
}

func deref(f *float64) float64 {
	if f == nil {
		return 0
	}
	return *f
}

func (h *Hub) lowBattery(s *model.Sensor, margin bool) bool {
	mv, pct := h.cfg.Sensors.LowBatteryMV, h.cfg.Sensors.LowBatteryPct
	if margin { // must rise clearly above the threshold to clear
		mv, pct = mv+100, pct+5
	}
	if s.BatteryMV > 0 {
		return s.BatteryMV < mv
	}
	if s.BatteryPct > 0 {
		return s.BatteryPct < pct
	}
	return false
}

func (h *Hub) evaluateBattery(ctx context.Context, u *model.Unit, s *model.Sensor) {
	key := unitKey(u.ID, model.AlertBattery)
	a := h.open[key]
	switch {
	case a == nil && h.lowBattery(s, false):
		a = &model.Alert{UnitID: &u.ID, Kind: model.AlertBattery, Severity: model.SevInfo, StartedAt: s.LastSeen, Detail: s.ID}
		h.openAlert(ctx, a)
		h.send(notify.Message{Event: model.SevInfo, Title: "alert.battery.title", Body: "alert.battery.body", Args: i18n.Args{
			"unit": u.Name, "sensor": h.sensorName(s.ID), "battery": batteryText(s),
		}})
	case a != nil && !h.lowBattery(s, true):
		h.resolve(ctx, a, s.LastSeen)
	}
}

func batteryText(s *model.Sensor) string {
	if s.BatteryMV > 0 {
		return fmt.Sprintf("%.2f V", float64(s.BatteryMV)/1000)
	}
	return fmt.Sprintf("%d%%", s.BatteryPct)
}

// checkOffline raises an alarm for units whose sensor went quiet.
func (h *Hub) checkOffline(ctx context.Context, now time.Time) {
	for _, u := range h.units {
		if u.SensorID == "" {
			continue
		}
		last := u.UpdatedAt
		if st := h.sensors[u.SensorID]; st != nil && st.rec.LastSeen.After(last) {
			last = st.rec.LastSeen
		}
		key := unitKey(u.ID, model.AlertOffline)
		if h.open[key] != nil || now.Sub(last) < h.cfg.Sensors.OfflineAfter {
			continue
		}
		a := &model.Alert{UnitID: &u.ID, Kind: model.AlertOffline, Severity: model.SevWarning, StartedAt: last, Detail: u.SensorID}
		h.openAlert(ctx, a)
		h.send(notify.Message{Event: model.SevWarning, Title: "alert.offline.title", Body: "alert.offline.body", Args: i18n.Args{
			"unit": u.Name, "sensor": h.sensorName(u.SensorID), "start": last,
		}, URL: h.link("")})
	}
}

// repeatAlerts re-sends unacknowledged critical alarms.
func (h *Hub) repeatAlerts(ctx context.Context, now time.Time) {
	if h.cfg.Alerts.Repeat <= 0 {
		return
	}
	for _, a := range h.open {
		if a.Severity != model.SevCritical || a.AckedAt != nil || a.LastNotifiedAt == nil || now.Sub(*a.LastNotifiedAt) < h.cfg.Alerts.Repeat {
			continue
		}
		var m notify.Message
		switch {
		case a.UnitID != nil && (a.Kind == model.AlertHigh || a.Kind == model.AlertLow):
			u := h.unitByID[*a.UnitID]
			if u == nil {
				continue
			}
			cur := deref(a.PeakC)
			if st := h.sensors[u.SensorID]; st != nil && st.live != nil {
				cur = st.live.TempC
			}
			m = h.tempAlertMessage(u, a, cur, now, true)
		case a.BatchID != nil:
			b, err := h.store.GetBatch(ctx, *a.BatchID)
			if err != nil {
				continue
			}
			m = h.coolingFailMessage(b)
			m.Reminder = true
		default:
			continue
		}
		a.LastNotifiedAt = &now
		a.NotifyCount++
		h.saveAlert(ctx, a)
		h.send(m)
	}
}

// AckAlert records who is handling an alert and what they did.
func (h *Hub) AckAlert(ctx context.Context, id int64, staff, action, note string) (*model.Alert, error) {
	staff, action = strings.TrimSpace(staff), strings.TrimSpace(action)
	if staff == "" {
		return nil, invalid("staff is required")
	}
	if len(staff) > 40 || len(action) > 200 || len(note) > 500 {
		return nil, invalid("text is too long")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	var a *model.Alert
	for _, o := range h.open {
		if o.ID == id {
			a = o
		}
	}
	if a == nil {
		var err error
		if a, err = h.store.GetAlert(ctx, id); err != nil {
			return nil, err
		}
	}
	now := h.now()
	if a.AckedAt == nil {
		a.AckedAt = &now
	}
	a.AckedBy = staff
	if action != "" {
		a.Action = action
	}
	if note = strings.TrimSpace(note); note != "" {
		a.Note = note
	}
	if err := h.saveAlert(ctx, a); err != nil {
		return nil, err
	}
	h.publishAlert(a)
	c := *a
	return &c, nil
}

// OpenAlerts returns unresolved alerts, oldest first.
func (h *Hub) OpenAlerts() []*model.Alert {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]*model.Alert, 0, len(h.open))
	for _, a := range h.open {
		c := *a
		out = append(out, &c)
	}
	sortAlerts(out)
	return out
}

func sortAlerts(as []*model.Alert) {
	for i := 1; i < len(as); i++ {
		for j := i; j > 0 && as[j].StartedAt.Before(as[j-1].StartedAt); j-- {
			as[j], as[j-1] = as[j-1], as[j]
		}
	}
}
