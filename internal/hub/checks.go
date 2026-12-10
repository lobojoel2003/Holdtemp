// SPDX-License-Identifier: AGPL-3.0-or-later

package hub

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/config"
	"github.com/lobojoel2003/holdtemp/internal/i18n"
	"github.com/lobojoel2003/holdtemp/internal/model"
	"github.com/lobojoel2003/holdtemp/internal/notify"
	"github.com/lobojoel2003/holdtemp/internal/store"
	"github.com/lobojoel2003/holdtemp/internal/temp"
)

// CheckInput is a manual probe reading. Temperatures are °C. The time is
// always the hub's clock: entries cannot be backdated.
type CheckInput struct {
	UnitID *int64  `json:"unit_id"`
	Item   string  `json:"item"`
	Kind   string  `json:"kind"`
	TempC  float64 `json:"temp_c"`
	Staff  string  `json:"staff"`
	Action string  `json:"action"`
	Note   string  `json:"note"`
}

func validCheckKind(k string) bool {
	switch k {
	case model.CheckHotHold, model.CheckColdHold, model.CheckReheat, model.CheckReceiving, model.CheckOther:
		return true
	}
	return false
}

// LogCheck records a manual check and alerts if it failed.
func (h *Hub) LogCheck(ctx context.Context, in CheckInput) (*model.Check, error) {
	in.Item, in.Staff, in.Action, in.Note = strings.TrimSpace(in.Item), strings.TrimSpace(in.Staff), strings.TrimSpace(in.Action), strings.TrimSpace(in.Note)
	switch {
	case math.IsNaN(in.TempC) || in.TempC < -60 || in.TempC > 300:
		return nil, invalid("temperature out of range")
	case len(in.Item) > 80 || len(in.Staff) > 40 || len(in.Action) > 200 || len(in.Note) > 500:
		return nil, invalid("text is too long")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	c := &model.Check{UnitID: in.UnitID, Item: in.Item, Kind: in.Kind, Time: h.now(), TempC: in.TempC, Staff: in.Staff, Action: in.Action, Note: in.Note}
	var u *model.Unit
	if in.UnitID != nil {
		if u = h.unitByID[*in.UnitID]; u == nil {
			return nil, invalid("unknown unit")
		}
		if c.Item == "" {
			c.Item = u.Name
		}
		if c.Kind == "" {
			c.Kind = map[string]string{model.KindHotHolding: model.CheckHotHold, model.KindCooler: model.CheckColdHold, model.KindFreezer: model.CheckColdHold}[u.Kind]
			if c.Kind == "" {
				c.Kind = model.CheckOther
			}
		}
		c.MinC, c.MaxC = u.MinC, u.MaxC
	} else {
		if c.Item == "" {
			return nil, invalid("say what was checked")
		}
		if !validCheckKind(c.Kind) {
			return nil, invalid("unknown check kind %q", c.Kind)
		}
		c.MinC, c.MaxC = model.CheckLimits(c.Kind)
	}
	if !validCheckKind(c.Kind) {
		return nil, invalid("unknown check kind %q", c.Kind)
	}
	probe := model.Unit{MinC: c.MinC, MaxC: c.MaxC}
	out, _ := probe.Excursion(c.TempC)
	c.OK = !out
	if err := h.store.InsertCheck(ctx, c); err != nil {
		return nil, err
	}
	if u != nil {
		cc := *c
		h.lastCheck[u.ID] = &cc
		delete(h.dueSent, u.ID)
	}
	h.bus.Publish(Event{Type: "check", Data: c})
	if !c.OK {
		action := c.Action
		h.send(notify.Message{Event: model.SevWarning, Title: "check.failed.title", Body: "check.failed.body", Args: i18n.Args{
			"item": c.Item, "temp": i18n.Temp(c.TempC), "limit": limitArg(c.MinC, c.MaxC), "action": i18n.Action(action), "staff": orDash(c.Staff),
		}, URL: h.link("checks")})
	}
	return c, nil
}

func limitArg(minC, maxC *float64) i18n.Limit {
	if maxC != nil {
		return i18n.Limit{C: *maxC, Max: true}
	}
	if minC != nil {
		return i18n.Limit{C: *minC}
	}
	return i18n.Limit{C: math.NaN()}
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// checkDueAt returns when the next manual check of u is due, for units with
// a check interval.
func (h *Hub) checkDueAt(u *model.Unit, now time.Time) (time.Time, bool) {
	if u.CheckEvery <= 0 {
		return time.Time{}, false
	}
	ref := u.CreatedAt
	if lc := h.lastCheck[u.ID]; lc != nil && lc.Time.After(ref) {
		ref = lc.Time
	}
	if opened, ok := h.kitchen.OpenedAt(now); ok && opened.After(ref) {
		ref = opened
	}
	return ref.Add(time.Duration(u.CheckEvery) * time.Second), true
}

// checksDue nudges the shift about manual checks that are due.
func (h *Hub) checksDue(ctx context.Context, now time.Time) {
	if !h.kitchen.OpenAt(now) {
		return
	}
	for _, u := range h.units {
		due, ok := h.checkDueAt(u, now)
		if !ok || now.Before(due) {
			continue
		}
		if sent, ok := h.dueSent[u.ID]; ok && !sent.Before(due) {
			continue
		}
		h.dueSent[u.ID] = now
		m := notify.Message{Event: "nudge", Title: "check.due.title", Body: "check.due.never", Args: i18n.Args{"unit": u.Name}, URL: h.link("checks")}
		if lc := h.lastCheck[u.ID]; lc != nil && now.Sub(lc.Time) < 24*time.Hour {
			m.Body = "check.due.body"
			m.Args["ago"] = now.Sub(lc.Time)
		}
		h.send(m)
	}
}

// ---------- settings ----------

// Settings are the kitchen settings editable in the app.
type Settings struct {
	Name     string   `json:"name"`
	TempUnit string   `json:"temp_unit"`
	Language string   `json:"language"`
	Hours    string   `json:"hours"`
	Staff    []string `json:"staff"`
}

func (h *Hub) loadSettings(ctx context.Context) error {
	m, err := h.store.Settings(ctx)
	if err != nil {
		return err
	}
	if v, ok := m["kitchen"]; ok {
		var s Settings
		if err := json.Unmarshal([]byte(v), &s); err == nil {
			h.applySettings(s)
		}
	}
	return nil
}

// LoadKitchen returns the kitchen settings as the hub would use them
// (configuration plus edits made in the app) without starting a hub.
func LoadKitchen(ctx context.Context, st *store.Store, k config.Kitchen) (config.Kitchen, error) {
	m, err := st.Settings(ctx)
	if err != nil {
		return k, err
	}
	if v, ok := m["kitchen"]; ok {
		var s Settings
		if err := json.Unmarshal([]byte(v), &s); err == nil {
			k.Name, k.TempUnit, k.Language, k.Hours, k.Staff = s.Name, s.TempUnit, s.Language, s.Hours, s.Staff
		}
	}
	return k, nil
}

func (h *Hub) applySettings(s Settings) {
	h.kitchen.Name, h.kitchen.TempUnit, h.kitchen.Language, h.kitchen.Hours, h.kitchen.Staff = s.Name, s.TempUnit, s.Language, s.Hours, s.Staff
}

// Settings returns the effective kitchen settings.
func (h *Hub) Settings() Settings {
	h.mu.Lock()
	defer h.mu.Unlock()
	k := h.kitchen
	staff := k.Staff
	if staff == nil {
		staff = []string{}
	}
	return Settings{Name: k.Name, TempUnit: string(k.Unit()), Language: k.Language, Hours: k.Hours, Staff: staff}
}

// UpdateSettings validates and saves kitchen settings.
func (h *Hub) UpdateSettings(ctx context.Context, s Settings) (Settings, error) {
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" || len(s.Name) > 80 {
		return s, invalid("kitchen name must be 1–80 characters")
	}
	u, err := temp.ParseUnit(s.TempUnit)
	if err != nil {
		return s, invalid("temperature unit must be F or C")
	}
	s.TempUnit = string(u)
	if !contains(config.Languages, s.Language) {
		return s, invalid("language must be one of %v", config.Languages)
	}
	if s.Hours = strings.TrimSpace(s.Hours); s.Hours != "" {
		if _, _, err := config.ParseHours(s.Hours); err != nil {
			return s, invalid("hours: %v", err)
		}
	}
	var staff []string
	seen := map[string]bool{}
	for _, p := range s.Staff {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		if len(p) > 40 {
			return s, invalid("staff names must be at most 40 characters")
		}
		seen[p] = true
		staff = append(staff, p)
	}
	if len(staff) > 50 {
		return s, invalid("at most 50 staff")
	}
	s.Staff = staff
	if s.Staff == nil {
		s.Staff = []string{}
	}
	b, _ := json.Marshal(s)
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.store.SetSetting(ctx, "kitchen", string(b)); err != nil {
		return s, err
	}
	h.applySettings(s)
	h.bus.Publish(Event{Type: "settings", Data: s})
	return s, nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
