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

	mqtt "github.com/eclipse/paho.mqtt.golang"

	"github.com/lobojoel2003/holdtemp/internal/config"
	"github.com/lobojoel2003/holdtemp/internal/hub"
	"github.com/lobojoel2003/holdtemp/internal/model"
	"github.com/lobojoel2003/holdtemp/internal/temp"
)

func clientOptions(cfg config.MQTT, clientID string, log *slog.Logger) *mqtt.ClientOptions {
	o := mqtt.NewClientOptions().
		AddBroker(cfg.Broker).
		SetClientID(clientID).
		SetAutoReconnect(true).
		SetConnectRetry(true).
		SetConnectRetryInterval(10*time.Second).
		SetMaxReconnectInterval(time.Minute).
		SetOrderMatters(false).
		SetKeepAlive(30*time.Second).
		SetWill(cfg.TopicPrefix+"/status/"+clientID, "offline", 1, true)
	if cfg.Username != "" {
		o.SetUsername(cfg.Username).SetPassword(cfg.Password)
	}
	o.SetConnectionLostHandler(func(_ mqtt.Client, err error) { log.Warn("mqtt connection lost", "err", err) })
	return o
}

// RunMQTT connects the hub to an MQTT broker: it subscribes to the
// configured reading topics and publishes unit state and alerts. It returns
// when ctx is done.
func RunMQTT(ctx context.Context, cfg config.MQTT, h *hub.Hub, log *slog.Logger) error {
	subs := cfg.Subscribe
	if len(subs) == 0 {
		subs = []config.Subscription{{Topic: cfg.TopicPrefix + "/readings/+", Format: "holdtemp"}}
	}
	o := clientOptions(cfg, cfg.ClientID, log)
	o.SetOnConnectHandler(func(c mqtt.Client) {
		log.Info("mqtt connected", "broker", cfg.Broker)
		c.Publish(cfg.TopicPrefix+"/status/"+cfg.ClientID, 1, true, "online")
		for _, s := range subs {
			s := s
			unit, _ := temp.ParseUnit(s.Unit)
			if unit == "" {
				unit = temp.C
			}
			tok := c.Subscribe(s.Topic, 0, func(_ mqtt.Client, m mqtt.Message) {
				r, err := ParseMQTT(s.Format, m.Topic(), m.Payload(), unit, time.Now())
				if err != nil {
					if !errors.Is(err, ErrNoTemperature) {
						log.Debug("mqtt payload ignored", "topic", m.Topic(), "err", err)
					}
					return
				}
				h.Ingest(ctx, r)
			})
			if tok.WaitTimeout(10*time.Second) && tok.Error() != nil {
				log.Error("mqtt subscribe failed", "topic", s.Topic, "err", tok.Error())
			}
		}
	})
	c := mqtt.NewClient(o)
	c.Connect() // retries in the background
	defer c.Disconnect(500)

	if !cfg.PublishState {
		<-ctx.Done()
		return nil
	}
	events, cancel := h.Bus().Subscribe()
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			c.Publish(cfg.TopicPrefix+"/status/"+cfg.ClientID, 1, true, "offline").WaitTimeout(time.Second)
			return nil
		case e, ok := <-events:
			if !ok {
				return nil
			}
			if !c.IsConnectionOpen() {
				continue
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
	o := clientOptions(c.MQTT, id, c.Log)
	o.SetOnConnectHandler(func(cl mqtt.Client) {
		c.Log.Info("mqtt connected", "broker", c.MQTT.Broker)
		cl.Publish(c.MQTT.TopicPrefix+"/status/"+id, 1, true, "online")
	})
	cl := mqtt.NewClient(o)
	cl.Connect()
	defer cl.Disconnect(500)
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
		cl.Publish(topic, 0, false, b)
		c.Log.Debug("forwarded", "sensor", r.SensorID, "temp_c", r.TempC)
	})
}
