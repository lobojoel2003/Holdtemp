// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/config"
	"github.com/lobojoel2003/holdtemp/internal/hub"
	"github.com/lobojoel2003/holdtemp/internal/model"
	"github.com/lobojoel2003/holdtemp/internal/mqtt"
	"github.com/lobojoel2003/holdtemp/internal/temp"
)

func newClient(cfg config.MQTT, clientID string, log *slog.Logger, onConnect func()) *mqtt.Client {
	return mqtt.New(mqtt.Options{
		Broker:    cfg.Broker,
		ClientID:  clientID,
		Username:  cfg.Username,
		Password:  cfg.Password,
		KeepAlive: 30 * time.Second,
		Will:      &mqtt.Message{Topic: cfg.TopicPrefix + "/status/" + clientID, Payload: []byte("offline"), QoS: 1, Retain: true},
		OnConnect: onConnect,
		Log:       log,
	})
}

// RunMQTT connects the hub to an MQTT broker: it subscribes to the
// configured reading topics and publishes unit state and alerts. It returns
// when ctx is done.
func RunMQTT(ctx context.Context, cfg config.MQTT, h *hub.Hub, log *slog.Logger) error {
	subs := cfg.Subscribe
	if len(subs) == 0 {
		subs = []config.Subscription{{Topic: cfg.TopicPrefix + "/readings/+", Format: "holdtemp"}}
	}
	status := cfg.TopicPrefix + "/status/" + cfg.ClientID
	var c *mqtt.Client
	c = newClient(cfg, cfg.ClientID, log, func() { c.Publish(status, 1, true, []byte("online")) })
	for _, s := range subs {
		s := s
		unit, _ := temp.ParseUnit(s.Unit)
		if unit == "" {
			unit = temp.C
		}
		if err := c.Subscribe(s.Topic, func(m mqtt.Message) {
			r, err := ParseMQTT(s.Format, m.Topic, m.Payload, unit, time.Now())
			if err != nil {
				if !errors.Is(err, ErrNoTemperature) {
					log.Debug("mqtt payload ignored", "topic", m.Topic, "err", err)
				}
				return
			}
			h.Ingest(ctx, r)
		}); err != nil {
			return err
		}
	}
	var events <-chan hub.Event
	if cfg.PublishState {
		ch, cancel := h.Bus().Subscribe()
		defer cancel()
		events = ch
	}
	runCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { c.Run(runCtx); close(done) }()
	defer func() { <-done }()
	defer stop()
	for {
		select {
		case <-ctx.Done():
			c.Publish(status, 1, true, []byte("offline"))
			return nil
		case e, ok := <-events:
			if !ok {
				return nil
			}
			switch e.Type {
			case "reading":
				ev, ok := e.Data.(hub.ReadingEvent)
				if !ok || ev.UnitSlug == "" {
					continue
				}
				b, _ := json.Marshal(map[string]any{
					"unit": ev.UnitSlug, "state": ev.State, "temp_c": round1(ev.TempC), "temp_f": round1(temp.CtoF(ev.TempC)),
					"humidity": ev.Humidity, "ts": ev.Time.UTC().Format(time.RFC3339),
				})
				c.Publish(cfg.TopicPrefix+"/state/"+ev.UnitSlug, 0, true, b)
			case "alert":
				b, _ := json.Marshal(e.Data)
				c.Publish(cfg.TopicPrefix+"/alerts", 1, false, b)
			}
		}
	}
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// ParseMQTT decodes one MQTT message in the given format.
func ParseMQTT(format, topic string, payload []byte, unit temp.Unit, now time.Time) (model.Reading, error) {
	last := topic
	if i := strings.LastIndex(topic, "/"); i >= 0 {
		last = topic[i+1:]
	}
	switch format {
	case "value":
		id := strings.TrimSuffix(topic, "/state")
		return ParseValue(payload, id, "mqtt", unit, now)
	case "holdtemp", "theengs", "ruuvi-gateway", "":
		return ParseJSON(payload, last, "mqtt", unit, now)
	}
	return model.Reading{}, fmt.Errorf("unknown MQTT format %q", format)
}

// Collector scans BLE on this machine and forwards readings to a hub over
// MQTT, for kitchens where the walk-in is out of Bluetooth range of the hub.
type Collector struct {
	MQTT     config.MQTT
	Adapter  string
	Allow    []string
	Every    time.Duration // per-sensor publish interval
	Log      *slog.Logger
	mu       sync.Mutex
	lastSent map[string]time.Time
}

// Run scans and publishes until ctx is done.
func (c *Collector) Run(ctx context.Context) error {
	if c.Every <= 0 {
		c.Every = 10 * time.Second
	}
	c.lastSent = map[string]time.Time{}
	host, _ := os.Hostname()
	id := "holdtemp-collect-" + host
	status := c.MQTT.TopicPrefix + "/status/" + id
	var cl *mqtt.Client
	cl = newClient(c.MQTT, id, c.Log, func() { cl.Publish(status, 1, true, []byte("online")) })
	runCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { cl.Run(runCtx); close(done) }()
	defer func() { <-done }()
	defer stop()
	return ScanBLE(ctx, c.Adapter, c.Allow, func(r model.Reading) {
		c.mu.Lock()
		if time.Since(c.lastSent[r.SensorID]) < c.Every {
			c.mu.Unlock()
			return
		}
		c.lastSent[r.SensorID] = time.Now()
		c.mu.Unlock()
		b, _ := json.Marshal(map[string]any{
			"id": r.SensorID, "model": r.Model, "temp_c": r.TempC, "humidity": r.Humidity,
			"battery_mv": r.BatteryMV, "battery_pct": r.BatteryPct, "rssi": r.RSSI, "ts": r.Time.UnixMilli(),
		})
		topic := c.MQTT.TopicPrefix + "/readings/" + strings.ReplaceAll(r.SensorID, ":", "")
		if err := cl.Publish(topic, 0, false, b); err == nil {
			c.Log.Debug("forwarded", "sensor", r.SensorID, "temp_c", r.TempC)
		}
	})
}
