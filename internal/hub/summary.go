// SPDX-License-Identifier: AGPL-3.0-or-later

package hub

import (
	"context"
	"math"
	"strconv"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/config"
	"github.com/lobojoel2003/holdtemp/internal/i18n"
	"github.com/lobojoel2003/holdtemp/internal/model"
	"github.com/lobojoel2003/holdtemp/internal/notify"
)

// dailySummary sends the morning summary once a day at the configured time.
func (h *Hub) dailySummary(ctx context.Context, now time.Time) {
	if h.cfg.Alerts.DailySummary == "" {
		return
	}
	at, err := config.ParseClock(h.cfg.Alerts.DailySummary)
	if err != nil {
		return
	}
	k := h.Kitchen()
	lt := now.In(k.Location())
	if lt.Hour()*60+lt.Minute() < at {
		return
	}
	day := lt.Format("2006-01-02")
	settings, err := h.store.Settings(ctx)
	if err != nil || settings["summary.last"] == day {
		return
	}
	if err := h.store.SetSetting(ctx, "summary.last", day); err != nil {
		h.log.Error("saving summary date", "err", err)
		return
	}
	m, err := h.Summary(ctx, now)
	if err != nil {
		h.log.Error("building summary", "err", err)
		return
	}
	h.mu.Lock()
	h.send(m)
	h.mu.Unlock()
}

// Summary builds the last-24-hours summary message.
func (h *Hub) Summary(ctx context.Context, now time.Time) (notify.Message, error) {
	from := now.Add(-24 * time.Hour)
	h.mu.Lock()
	units := append([]*model.Unit(nil), h.units...)
	name := h.kitchen.Name
	h.mu.Unlock()
	m := notify.Message{Event: "summary", Title: "summary.title", Args: i18n.Args{"kitchen": name}, URL: h.link("")}
	for _, u := range units {
		if u.SensorID == "" {
			continue
		}
		pts, err := h.store.Series(ctx, u.ID, from, now, 25*time.Hour)
		if err != nil {
			return m, err
		}
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, p := range pts {
			lo, hi = math.Min(lo, p.Min), math.Max(hi, p.Max)
		}
		if len(pts) == 0 {
			m.Lines = append(m.Lines, notify.Line{Key: "summary.noData", Args: i18n.Args{"unit": u.Name}})
			continue
		}
		m.Lines = append(m.Lines, notify.Line{Key: "summary.line", Args: i18n.Args{"unit": u.Name, "min": i18n.Temp(lo), "max": i18n.Temp(hi)}})
	}
	alerts, err := h.store.ListAlerts(ctx, from, now)
	if err != nil {
		return m, err
	}
	n := 0
	for _, a := range alerts {
		if a.Kind != model.AlertBattery {
			n++
		}
	}
	if n == 0 {
		m.Lines = append(m.Lines, notify.Line{Key: "summary.ok"})
	} else {
		m.Lines = append(m.Lines, notify.Line{Key: "summary.alarms", Args: i18n.Args{"count": strconv.Itoa(n)}})
	}
	return m, nil
}

// prune deletes readings past the retention period, once a day.
func (h *Hub) prune(ctx context.Context, now time.Time) {
	if h.cfg.Sensors.RetentionDays <= 0 || now.Sub(h.lastPrune) < 24*time.Hour {
		return
	}
	h.lastPrune = now
	n, err := h.store.PruneReadings(ctx, now.AddDate(0, 0, -h.cfg.Sensors.RetentionDays))
	if err != nil {
		h.log.Error("pruning readings", "err", err)
		return
	}
	if n > 0 {
		h.log.Info("pruned old readings", "count", n)
	}
}

// TestMessage is the message sent by "Send test notification".
func TestMessage(kitchen string) notify.Message {
	return notify.Message{Event: "info", Title: "test.title", Body: "test.body", Args: i18n.Args{"kitchen": kitchen}}
}
