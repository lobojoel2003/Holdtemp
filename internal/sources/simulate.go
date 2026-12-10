// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"hash/fnv"
	"math"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/model"
	"github.com/lobojoel2003/holdtemp/internal/temp"
)

// SimSensor is a simulated sensor with a repeatable temperature curve.
type SimSensor struct {
	ID        string
	Model     string
	BaseF     float64 // set point, °F
	SwingF    float64 // compressor cycle amplitude
	DoorF     float64 // size of door-opening spikes
	DefrostF  float64 // freezer defrost rise (every 6 h)
	BatteryMV int
	// Fault, if set, adds a temperature rise (°F) at a given time.
	Fault func(t time.Time) float64
}

// TempC returns the simulated temperature at t.
func (s SimSensor) TempC(t time.Time) float64 {
	min := float64(t.Unix()) / 60
	f := s.BaseF + s.SwingF*math.Sin(2*math.Pi*min/23)
	lt := t.Local()
	hour := lt.Hour()
	busy := (hour >= 11 && hour < 14) || (hour >= 17 && hour < 21)
	if s.DoorF > 0 && busy {
		// A door opening most quarter hours during service, decaying over ~6 min.
		slot := t.Unix() / 900
		if noise(s.ID, slot) > 0.35 {
			into := float64(t.Unix()%900) / 60
			if into < 6 {
				f += s.DoorF * (1 - into/6) * (0.6 + 0.4*noise(s.ID+"d", slot))
			}
		}
	}
	if s.DefrostF > 0 {
		into := math.Mod(float64(t.Unix())/60, 360)
		if into < 25 {
			f += s.DefrostF * math.Sin(math.Pi*into/25)
		}
	}
	if s.Fault != nil {
		f += s.Fault(t)
	}
	f += (noise(s.ID+"n", t.Unix()/60) - 0.5) * 0.3
	return math.Round(temp.FtoC(f)*100) / 100
}

func noise(key string, n int64) float64 {
	h := fnv.New64a()
	h.Write([]byte(key))
	var b [8]byte
	for i := range b {
		b[i] = byte(n >> (8 * i))
	}
	h.Write(b[:])
	return float64(h.Sum64()%10000) / 10000
}

// Reading returns the simulated reading at t.
func (s SimSensor) Reading(t time.Time) model.Reading {
	h := 50 + 20*noise(s.ID+"h", t.Unix()/600)
	return model.Reading{SensorID: s.ID, Model: s.Model, Source: "simulator", Time: t, TempC: s.TempC(t), Humidity: &h, BatteryMV: s.BatteryMV, RSSI: -60 - int(noise(s.ID+"r", t.Unix()/30)*20)}
}

// Simulate emits a reading for every sensor every interval until ctx is done.
func Simulate(ctx context.Context, sensors []SimSensor, every time.Duration, sink Sink) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		now := time.Now()
		for _, s := range sensors {
			sink.Ingest(ctx, s.Reading(now))
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
