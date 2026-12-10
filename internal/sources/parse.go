// SPDX-License-Identifier: AGPL-3.0-or-later

// Package sources feeds readings into the hub: the built-in BLE scanner,
// MQTT (remote collectors, Theengs/OpenMQTTGateway, Ruuvi Gateway,
// ESPHome), HTTP pushes, and a simulator for demos.
package sources

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/lobojoel2003/holdtemp/drivers"
	"github.com/lobojoel2003/holdtemp/internal/model"
	"github.com/lobojoel2003/holdtemp/internal/temp"
)

// Sink receives readings (the hub).
type Sink interface {
	Ingest(ctx context.Context, r model.Reading)
}

// ErrNoTemperature means a payload was understood but carried no
// temperature (for example a gateway forwarding some other device).
var ErrNoTemperature = errors.New("no temperature in payload")

// FromDriver converts a decoded advertisement into a hub reading.
func FromDriver(d drivers.Reading, address, source string, rssi int, at time.Time) model.Reading {
	id := d.MAC
	if id == "" {
		id = drivers.NormalizeMAC(address)
	}
	r := model.Reading{SensorID: id, Model: d.Model, Source: source, Time: at, TempC: d.TempC, BatteryMV: d.BatteryMV, BatteryPct: d.BatteryPct, RSSI: rssi}
	if d.HasHumidity() {
		h := d.Humidity
		r.Humidity = &h
	}
	return r
}

// DecodeRaw decodes a raw advertisement given as hex.
func DecodeRaw(hexData, address, source string, rssi int, at time.Time) (model.Reading, error) {
	raw, err := hex.DecodeString(strings.TrimSpace(hexData))
	if err != nil {
		return model.Reading{}, fmt.Errorf("advertisement is not hex: %w", err)
	}
	ad, err := drivers.ParseAdvertisement(raw)
	if err != nil {
		return model.Reading{}, err
	}
	d, ok := drivers.Decode(ad)
	if !ok {
		return model.Reading{}, ErrNoTemperature
	}
	return FromDriver(d, address, source, rssi, at), nil
}

type object map[string]json.RawMessage

func (o object) str(keys ...string) string {
	for _, k := range keys {
		if v, ok := o[k]; ok {
			var s string
			if json.Unmarshal(v, &s) == nil && s != "" {
				return s
			}
			if n, err := strconv.ParseFloat(string(v), 64); err == nil {
				return strconv.FormatFloat(n, 'f', -1, 64)
			}
		}
	}
	return ""
}

func (o object) num(keys ...string) (float64, bool) {
	for _, k := range keys {
		v, ok := o[k]
		if !ok {
			continue
		}
		var n float64
		if json.Unmarshal(v, &n) == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
			return n, true
		}
		var s string
		if json.Unmarshal(v, &s) == nil {
			if n, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
				return n, true
			}
		}
	}
	return 0, false
}

// parseTime accepts Unix seconds or milliseconds (number or string) or
// RFC 3339.
func parseTime(o object, keys ...string) time.Time {
	for _, k := range keys {
		if n, ok := o.num(k); ok && n > 0 {
			if n > 1e12 {
				return time.UnixMilli(int64(n))
			}
			return time.Unix(int64(n), 0)
		}
		if s := o.str(k); s != "" {
			if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
				return t
			}
		}
	}
	return time.Time{}
}

// ParseJSON reads one reading in Holdtemp's own format, which also accepts
// the field names used by Theengs Gateway, OpenMQTTGateway, Tasmota-style
// bridges and most hand-written ESP32 sketches:
//
//	{"id": "walk-in-probe", "temp_c": 3.4, "humidity": 71, "battery_mv": 2950}
//	{"id": "AA:BB:…", "tempc": 3.4, "hum": 71, "batt": 80}
//	{"sensor": "line-probe", "temp_f": 38.1}
//	{"id": "…", "data": "0201061BFF9904…"}   (raw advertisement, decoded)
//
// fallbackID is used when the payload names no sensor (e.g. the topic).
// def is the unit of a bare "temperature" or "temp" field.
func ParseJSON(b []byte, fallbackID, source string, def temp.Unit, now time.Time) (model.Reading, error) {
	var o object
	if err := json.Unmarshal(b, &o); err != nil {
		return model.Reading{}, fmt.Errorf("not a JSON object: %w", err)
	}
	return parseObject(o, fallbackID, source, def, now)
}

func parseObject(o object, fallbackID, source string, def temp.Unit, now time.Time) (model.Reading, error) {
	id := o.str("id", "sensor_id", "sensor", "mac")
	if id == "" {
		id = fallbackID
	}
	if id == "" {
		return model.Reading{}, errors.New("payload names no sensor")
	}
	id = drivers.NormalizeMAC(id)
	at := parseTime(o, "ts", "time", "timestamp")
	if at.IsZero() || at.After(now.Add(time.Minute)) {
		at = now
	}
	rssi, _ := o.num("rssi")

	// A raw advertisement: decode it with the drivers.
	if data := o.str("data"); data != "" {
		if _, err := hex.DecodeString(data); err == nil {
			return DecodeRaw(data, id, source, int(rssi), at)
		}
	}
	r := model.Reading{SensorID: id, Source: source, Time: at, RSSI: int(rssi), Model: o.str("model", "model_id")}
	switch {
	case has(o, "temp_c", "tempc", "temperature_c"):
		r.TempC, _ = o.num("temp_c", "tempc", "temperature_c")
	case has(o, "temp_f", "tempf", "temperature_f"):
		f, _ := o.num("temp_f", "tempf", "temperature_f")
		r.TempC = temp.FtoC(f)
	case has(o, "temperature", "temp"):
		v, _ := o.num("temperature", "temp")
		r.TempC = temp.ToC(v, def)
	case o.str("manufacturerdata") != "":
		return decodeTheengsRaw(o, id, source, int(rssi), at)
	default:
		return model.Reading{}, ErrNoTemperature
	}
	if h, ok := o.num("humidity", "hum"); ok && h >= 0 && h <= 100 {
		r.Humidity = &h
	}
	if mv, ok := o.num("battery_mv"); ok {
		r.BatteryMV = int(mv)
	} else if v, ok := o.num("volt", "voltage", "battery_v"); ok {
		if v < 10 {
			v *= 1000
		}
		r.BatteryMV = int(v)
	}
	if p, ok := o.num("battery_pct", "batt", "battery"); ok && p >= 0 && p <= 100 {
		r.BatteryPct = int(p)
	}
	return r, nil
}

func has(o object, keys ...string) bool {
	_, ok := o.num(keys...)
	return ok
}

// decodeTheengsRaw handles gateway messages that carry the undecoded
// manufacturer or service data in hex.
func decodeTheengsRaw(o object, id, source string, rssi int, at time.Time) (model.Reading, error) {
	ad := drivers.Advertisement{Address: id, ManufacturerData: map[uint16][]byte{}, ServiceData: map[uint16][]byte{}}
	if md, err := hex.DecodeString(o.str("manufacturerdata")); err == nil && len(md) >= 2 {
		ad.ManufacturerData[uint16(md[0])|uint16(md[1])<<8] = md[2:]
	}
	if sd, err := hex.DecodeString(o.str("servicedata")); err == nil {
		u := strings.TrimPrefix(strings.ToLower(o.str("servicedatauuid")), "0x")
		if n, err := strconv.ParseUint(u, 16, 16); err == nil {
			ad.ServiceData[uint16(n)] = sd
		}
	}
	d, ok := drivers.Decode(ad)
	if !ok {
		return model.Reading{}, ErrNoTemperature
	}
	return FromDriver(d, id, source, rssi, at), nil
}

// ParseBatch reads a JSON reading, an array of readings, or
// {"readings": [...]}. Entries without a temperature are skipped.
func ParseBatch(b []byte, source string, def temp.Unit, now time.Time) ([]model.Reading, error) {
	b = bytes.TrimSpace(b)
	var list []object
	switch {
	case len(b) > 0 && b[0] == '[':
		if err := json.Unmarshal(b, &list); err != nil {
			return nil, err
		}
	default:
		var o object
		if err := json.Unmarshal(b, &o); err != nil {
			return nil, fmt.Errorf("not JSON: %w", err)
		}
		if raw, ok := o["readings"]; ok {
			if err := json.Unmarshal(raw, &list); err != nil {
				return nil, err
			}
		} else {
			list = []object{o}
		}
	}
	var out []model.Reading
	var firstErr error
	for _, o := range list {
		r, err := parseObject(o, "", source, def, now)
		if err != nil {
			if !errors.Is(err, ErrNoTemperature) && firstErr == nil {
				firstErr = err
			}
			continue
		}
		out = append(out, r)
	}
	if len(out) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

// ParseRuuviGatewayHTTP reads the Ruuvi Gateway's "custom HTTP server"
// format: {"data": {"gw_mac": …, "tags": {"MAC": {"rssi": …, "timestamp": …, "data": "hex"}}}}.
func ParseRuuviGatewayHTTP(b []byte, now time.Time) ([]model.Reading, error) {
	var doc struct {
		Data struct {
			Tags map[string]object `json:"tags"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	if doc.Data.Tags == nil {
		return nil, errors.New("no data.tags in Ruuvi Gateway payload")
	}
	var out []model.Reading
	for mac, tag := range doc.Data.Tags {
		at := parseTime(tag, "timestamp")
		if at.IsZero() || at.After(now.Add(time.Minute)) {
			at = now
		}
		rssi, _ := tag.num("rssi")
		r, err := DecodeRaw(tag.str("data"), mac, "ruuvi-gateway", int(rssi), at)
		if err != nil {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

// ParseRuuviStation reads the data forwarding payload of the Ruuvi Station
// phone app: {"tags": [{"id": "MAC", "temperature": °C, "humidity": %, "voltage": V, "rssi": dBm}, …]}.
func ParseRuuviStation(b []byte, now time.Time) ([]model.Reading, error) {
	var doc struct {
		Tags []object `json:"tags"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	var out []model.Reading
	for _, tag := range doc.Tags {
		r, err := parseObject(tag, "", "ruuvi-station", temp.C, now)
		if err != nil {
			continue
		}
		r.Time = now // phone clocks are not trusted
		if r.Model == "" {
			r.Model = "RuuviTag"
		}
		out = append(out, r)
	}
	return out, nil
}

// ParseValue reads a bare number payload (ESPHome, Tasmota single values).
func ParseValue(b []byte, id, source string, u temp.Unit, now time.Time) (model.Reading, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return model.Reading{}, fmt.Errorf("payload %q is not a number", truncate(string(b), 40))
	}
	return model.Reading{SensorID: id, Source: source, Time: now, TempC: temp.ToC(v, u)}, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
