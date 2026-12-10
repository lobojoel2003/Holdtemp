// SPDX-License-Identifier: AGPL-3.0-or-later

package hub

import (
	"context"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/i18n"
	"github.com/lobojoel2003/holdtemp/internal/model"
	"github.com/lobojoel2003/holdtemp/internal/notify"
	"github.com/lobojoel2003/holdtemp/internal/temp"
)

// Stage is one cooling deadline, measured from the start of the batch.
type Stage struct {
	N       int           `json:"n"` // 1 = 70 °F, 2 = 41 °F
	TargetC float64       `json:"target_c"`
	Within  time.Duration `json:"-"`
	WithinS int64         `json:"within_s"`
}

// Stages returns the Food Code 3-501.14 deadlines for a profile.
func Stages(profile string) []Stage {
	switch profile {
	case model.ProfileCooked:
		return []Stage{
			{N: 1, TargetC: temp.CoolStage1C, Within: 2 * time.Hour, WithinS: 7200},
			{N: 2, TargetC: temp.CoolStage2C, Within: 6 * time.Hour, WithinS: 21600},
		}
	case model.ProfileAmbient:
		return []Stage{{N: 2, TargetC: temp.CoolStage2C, Within: 4 * time.Hour, WithinS: 14400}}
	}
	return nil
}

func stageMet(b *model.Batch, n int) *time.Time {
	if n == 1 {
		return b.Stage1At
	}
	return b.Stage2At
}

func setStageMet(b *model.Batch, n int, at time.Time) {
	t := at
	if n == 1 {
		b.Stage1At = &t
	} else {
		b.Stage2At = &t
	}
}

// nextStage returns the first stage the batch has not met.
func nextStage(b *model.Batch) (Stage, bool) {
	for _, s := range Stages(b.Profile) {
		if stageMet(b, s.N) == nil {
			return s, true
		}
	}
	return Stage{}, false
}

// applyCoolingTemp records stages reached by a temperature. It reports
// whether the batch passed.
func applyCoolingTemp(b *model.Batch, t float64, at time.Time) bool {
	if b.Status != model.BatchActive || at.Before(b.StartedAt) {
		return false
	}
	for _, s := range Stages(b.Profile) {
		if stageMet(b, s.N) == nil && t <= s.TargetC+1e-9 && !at.After(b.StartedAt.Add(s.Within)) {
			setStageMet(b, s.N, at)
		}
	}
	if _, more := nextStage(b); !more {
		b.Status = model.BatchPassed
		end := at
		b.EndedAt = &end
		return true
	}
	return false
}

// CoolingStart is the input of StartCooling.
type CoolingStart struct {
	Item     string   `json:"item"`
	Profile  string   `json:"profile"`
	TempC    *float64 `json:"temp_c"`
	SensorID string   `json:"sensor_id"`
	Staff    string   `json:"staff"`
	Note     string   `json:"note"`
}

// StartCooling starts the clock on a new batch.
func (h *Hub) StartCooling(ctx context.Context, in CoolingStart) (*model.Batch, error) {
	in.Item, in.Staff = strings.TrimSpace(in.Item), strings.TrimSpace(in.Staff)
	if in.Profile == "" {
		in.Profile = model.ProfileCooked
	}
	switch {
	case in.Item == "" || len(in.Item) > 80:
		return nil, invalid("item must be 1–80 characters")
	case Stages(in.Profile) == nil:
		return nil, invalid("profile must be %q or %q", model.ProfileCooked, model.ProfileAmbient)
	case len(in.Staff) > 40 || len(in.Note) > 500:
		return nil, invalid("text is too long")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	source := "manual"
	if in.SensorID != "" {
		st := h.sensors[in.SensorID]
		if st == nil {
			return nil, invalid("unknown sensor %q", in.SensorID)
		}
		if in.TempC == nil && st.live != nil && now.Sub(st.live.Time) < 5*time.Minute {
			t := st.live.TempC
			in.TempC = &t
			source = "sensor"
		}
	}
	if in.TempC == nil || math.IsNaN(*in.TempC) || *in.TempC < -50 || *in.TempC > 120 {
		return nil, invalid("a starting temperature is required")
	}
	// A batch must start above its first target, or it would "pass" at
	// once (for example a probe still sitting in the walk-in).
	if first := Stages(in.Profile)[0]; *in.TempC <= first.TargetC+1e-9 {
		return nil, invalid("the food is already at or below %s (%s): start the cooling log while it is hotter than that",
			temp.Format(first.TargetC, temp.F), temp.Format(first.TargetC, temp.C))
	}
	b := &model.Batch{Item: in.Item, Profile: in.Profile, StartedAt: now, StartTempC: *in.TempC, SensorID: in.SensorID, Staff: in.Staff, Status: model.BatchActive, Note: strings.TrimSpace(in.Note)}
	if err := h.store.InsertBatch(ctx, b); err != nil {
		return nil, err
	}
	if err := h.addCoolingPoint(ctx, b, *in.TempC, now, in.Staff, source); err != nil {
		return nil, err
	}
	h.batches[b.ID] = b
	h.armed[b.ID] = source == "sensor"
	h.log.Info("cooling started", "batch", b.ID, "item", b.Item, "profile", b.Profile)
	h.publishBatch(b)
	c := *b
	return &c, nil
}

func (h *Hub) addCoolingPoint(ctx context.Context, b *model.Batch, t float64, at time.Time, staff, source string) error {
	p := &model.CoolingPoint{BatchID: b.ID, Time: at, TempC: t, Staff: staff, Source: source}
	if err := h.store.InsertCoolingPoint(ctx, p); err != nil {
		return err
	}
	tc, ta := t, at
	b.LastTempC, b.LastTempAt = &tc, &ta
	if applyCoolingTemp(b, t, at) {
		h.batchPassed(ctx, b)
	}
	return h.store.UpdateBatch(ctx, b)
}

func (h *Hub) batchPassed(ctx context.Context, b *model.Batch) {
	delete(h.batches, b.ID)
	delete(h.armed, b.ID)
	h.log.Info("cooling passed", "batch", b.ID, "item", b.Item)
	h.send(notify.Message{Event: model.SevInfo, Title: "cooling.passed.title", Body: "cooling.passed.body", Args: i18n.Args{
		"item": b.Item, "target": i18n.Temp(temp.CoolStage2C), "duration": b.EndedAt.Sub(b.StartedAt), "start": b.StartedAt,
	}, URL: h.link("cooling")})
}

// LogCoolingTemp adds a probe reading to an active batch.
func (h *Hub) LogCoolingTemp(ctx context.Context, id int64, t float64, staff string) (*model.Batch, error) {
	if math.IsNaN(t) || t < -50 || t > 120 {
		return nil, invalid("temperature out of range")
	}
	if staff = strings.TrimSpace(staff); len(staff) > 40 {
		return nil, invalid("staff is too long")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	b := h.batches[id]
	if b == nil {
		if _, err := h.store.GetBatch(ctx, id); err != nil {
			return nil, err
		}
		return nil, invalid("this batch is no longer active")
	}
	now := h.now()
	if err := h.addCoolingPoint(ctx, b, t, now, staff, "manual"); err != nil {
		return nil, err
	}
	h.publishBatch(b)
	c := *b
	return &c, nil
}

// coolingSensorReading feeds a linked probe into a batch, logging a point
// every five minutes and whenever a stage is reached. Until the probe has
// read above the next target (it is in the food, not still in a cooler),
// its readings are not used.
func (h *Hub) coolingSensorReading(ctx context.Context, b *model.Batch, r *model.Reading) {
	if r.Time.Before(b.StartedAt) {
		return
	}
	next, ok := nextStage(b)
	if ok && !h.armed[b.ID] {
		if r.TempC <= next.TargetC {
			return
		}
		h.armed[b.ID] = true
	}
	crossing := ok && r.TempC <= next.TargetC
	if !crossing && b.LastTempAt != nil && r.Time.Sub(*b.LastTempAt) < 5*time.Minute {
		return
	}
	if err := h.addCoolingPoint(ctx, b, r.TempC, r.Time, "", "sensor"); err != nil {
		h.log.Error("saving cooling point", "err", err)
	}
	h.publishBatch(b)
}

// coolingTick enforces deadlines, warns before them and nudges the shift.
func (h *Hub) coolingTick(ctx context.Context, now time.Time) {
	for _, b := range h.batches {
		s, ok := nextStage(b)
		if !ok {
			continue
		}
		deadline := b.StartedAt.Add(s.Within)
		changed := false
		switch {
		case !now.Before(deadline):
			b.Status, b.FailStage = model.BatchFailed, s.N
			b.EndedAt = &deadline
			delete(h.batches, b.ID)
			delete(h.armed, b.ID)
			if err := h.store.UpdateBatch(ctx, b); err != nil {
				h.log.Error("saving batch", "err", err)
			}
			a := &model.Alert{BatchID: &b.ID, Kind: model.AlertCooling, Severity: model.SevCritical, StartedAt: deadline, PeakC: b.LastTempC, Detail: b.Item}
			h.openAlert(ctx, a)
			h.send(h.coolingFailMessage(b))
			h.publishBatch(b)
			continue
		case h.cfg.Cooling.WarnBefore > 0 && !now.Before(deadline.Add(-h.cfg.Cooling.WarnBefore)) && b.Warned&(1<<s.N) == 0:
			b.Warned |= 1 << s.N
			changed = true
			last := math.NaN()
			at := b.StartedAt
			if b.LastTempC != nil {
				last, at = *b.LastTempC, *b.LastTempAt
			}
			h.send(notify.Message{Event: model.SevWarning, Title: "cooling.warn.title", Body: "cooling.warn.body", Args: i18n.Args{
				"item": b.Item, "remaining": deadline.Sub(now), "target": i18n.Temp(s.TargetC), "deadline": deadline,
				"temp": i18n.Temp(last), "at": at,
			}, URL: h.link("cooling")})
		case b.SensorID == "" && h.cfg.Cooling.NudgeEvery > 0:
			last := b.StartedAt
			for _, t := range []*time.Time{b.LastTempAt, b.NudgedAt} {
				if t != nil && t.After(last) {
					last = *t
				}
			}
			if now.Sub(last) >= h.cfg.Cooling.NudgeEvery {
				n := now
				b.NudgedAt = &n
				changed = true
				h.send(notify.Message{Event: "nudge", Title: "cooling.nudge.title", Body: "cooling.nudge.body", Args: i18n.Args{
					"item": b.Item, "target": i18n.Temp(s.TargetC), "deadline": deadline,
				}, URL: h.link("cooling")})
			}
		}
		if changed {
			if err := h.store.UpdateBatch(ctx, b); err != nil {
				h.log.Error("saving batch", "err", err)
			}
		}
	}
}

func (h *Hub) coolingFailMessage(b *model.Batch) notify.Message {
	m := notify.Message{Event: model.SevCritical, Title: "cooling.fail2.title", Body: "cooling.fail2.body", URL: h.link("cooling"), Args: i18n.Args{
		"item": b.Item, "start": b.StartedAt, "target": i18n.Temp(temp.CoolStage2C), "reheat": i18n.Temp(temp.ReheatMinC), "hours": "6",
	}}
	if b.Profile == model.ProfileAmbient {
		m.Args["hours"] = "4"
	}
	if b.FailStage == 1 {
		m.Title, m.Body = "cooling.fail1.title", "cooling.fail1.body"
		m.Args["target"] = i18n.Temp(temp.CoolStage1C)
	}
	return m
}

// Cooling actions.
const (
	ActionReheatRestart = "reheat_restart"
	ActionDiscard       = "discard"
)

// ResolveCooling records what was done with a failed (or abandoned) batch.
// After a stage 1 failure the food may be reheated and cooled again; the
// new batch is returned.
func (h *Hub) ResolveCooling(ctx context.Context, id int64, action, staff, note string, reheatTempC *float64) (*model.Batch, *model.Batch, error) {
	staff, note = strings.TrimSpace(staff), strings.TrimSpace(note)
	if len(staff) > 40 || len(note) > 500 {
		return nil, nil, invalid("text is too long")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	b := h.batches[id]
	if b == nil {
		var err error
		if b, err = h.store.GetBatch(ctx, id); err != nil {
			return nil, nil, err
		}
	}
	now := h.now()
	if b.Action != "" {
		return nil, nil, invalid("this batch was already resolved (%s)", b.Action)
	}
	switch action {
	case ActionDiscard:
		if b.Status == model.BatchPassed {
			return nil, nil, invalid("this batch passed; nothing to discard")
		}
		if b.Status == model.BatchActive {
			b.Status = model.BatchDiscarded
			b.EndedAt = &now
			delete(h.batches, b.ID)
			delete(h.armed, b.ID)
		}
	case ActionReheatRestart:
		if b.Status != model.BatchFailed || b.FailStage != 1 {
			return nil, nil, invalid("reheating is only allowed after missing the 2-hour stage; food that missed the 6-hour stage must be discarded")
		}
		if reheatTempC != nil && *reheatTempC < temp.ReheatMinC-1e-9 {
			return nil, nil, invalid("reheat to at least %s (%s) before cooling again",
				temp.Format(temp.ReheatMinC, temp.F), temp.Format(temp.ReheatMinC, temp.C))
		}
	default:
		return nil, nil, invalid("action must be %q or %q", ActionReheatRestart, ActionDiscard)
	}
	b.Action = action
	if note != "" {
		b.Note = strings.TrimSpace(b.Note + "\n" + note)
	}
	if err := h.store.UpdateBatch(ctx, b); err != nil {
		return nil, nil, err
	}
	if a := h.open[batchKey(b.ID)]; a != nil {
		a.Action, a.AckedBy = action, staff
		if a.AckedAt == nil {
			a.AckedAt = &now
		}
		h.resolve(ctx, a, now)
	}
	h.publishBatch(b)
	old := *b
	if action != ActionReheatRestart {
		return &old, nil, nil
	}
	t := temp.ReheatMinC
	if reheatTempC != nil {
		t = *reheatTempC
	}
	nb := &model.Batch{Item: b.Item, Profile: b.Profile, StartedAt: now, StartTempC: t, SensorID: b.SensorID, Staff: staff, Status: model.BatchActive, Note: "Restarted after reheating (batch #" + strconv.FormatInt(b.ID, 10) + ")"}
	if err := h.store.InsertBatch(ctx, nb); err != nil {
		return &old, nil, err
	}
	if err := h.addCoolingPoint(ctx, nb, t, now, staff, "manual"); err != nil {
		return &old, nil, err
	}
	h.batches[nb.ID] = nb
	h.armed[nb.ID] = false
	h.publishBatch(nb)
	restarted := *nb
	return &old, &restarted, nil
}

// BatchView is a batch with its deadlines worked out, for the app.
type BatchView struct {
	*model.Batch
	Stages   []StageView `json:"stages"`
	Deadline *time.Time  `json:"deadline"` // next unmet deadline
	Target   *float64    `json:"target_c"`
}

// StageView describes one stage of a batch.
type StageView struct {
	Stage
	Deadline time.Time  `json:"deadline"`
	MetAt    *time.Time `json:"met_at"`
}

// View works out a batch's deadlines.
func View(b *model.Batch) BatchView {
	v := BatchView{Batch: b}
	for _, s := range Stages(b.Profile) {
		sv := StageView{Stage: s, Deadline: b.StartedAt.Add(s.Within), MetAt: stageMet(b, s.N)}
		v.Stages = append(v.Stages, sv)
		if sv.MetAt == nil && v.Deadline == nil && b.Status == model.BatchActive {
			d, t := sv.Deadline, s.TargetC
			v.Deadline, v.Target = &d, &t
		}
	}
	return v
}

func (h *Hub) publishBatch(b *model.Batch) {
	c := *b
	h.bus.Publish(Event{Type: "cooling", Data: View(&c)})
}

// ActiveBatches returns batches in progress.
func (h *Hub) ActiveBatches() []BatchView {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]BatchView, 0, len(h.batches))
	for _, b := range h.batches {
		c := *b
		out = append(out, View(&c))
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].StartedAt.Before(out[j-1].StartedAt); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}
