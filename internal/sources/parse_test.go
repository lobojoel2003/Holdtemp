// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/temp"
)

var now = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestParseJSONVariants(t *testing.T) {
	cases := []struct {
		name, payload, fallback string
		id                      string
		tempC                   float64
	}{
		{"holdtemp", `{"id":"walk-in-probe","temp_c":3.4,"humidity":71,"battery_mv":2950}`, "", "walk-in-probe", 3.4},
		{"fahrenheit", `{"sensor":"line","temp_f":41}`, "", "line", 5},
		{"theengs", `{"id":"a4:c1:38:12:34:56","model":"LYWSD03MMC","tempc":2.5,"tempf":36.5,"hum":80,"batt":91,"volt":2.95,"rssi":-70}`, "", "A4:C1:38:12:34:56", 2.5},
		{"fallback id", `{"temperature":4.0}`, "A4C138123456", "A4:C1:38:12:34:56", 4},
		{"string numbers", `{"id":"x","temp_c":"6.25"}`, "", "x", 6.25},
		{"raw advert", `{"gw_mac":"AA:AA:AA:AA:AA:AA","rssi":-60,"ts":"1765108800","data":"0201061BFF99040512FC5394C37C0004FFFC040CAC364200CDCBB8334C884F"}`, "CBB8334C884F", "CB:B8:33:4C:88:4F", 24.3},
		{"theengs raw", `{"id":"CB:B8:33:4C:88:4F","manufacturerdata":"99040512FC5394C37C0004FFFC040CAC364200CDCBB8334C884F"}`, "", "CB:B8:33:4C:88:4F", 24.3},
		{"theengs service data", `{"id":"A4:C1:38:00:00:01","servicedata":"4000010164 02CA09","servicedatauuid":"0xfcd2"}`, "", "", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, err := ParseJSON([]byte(c.payload), c.fallback, "mqtt", temp.C, now)
			if c.id == "" {
				if err == nil {
					t.Fatalf("want error, got %+v", r)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if r.SensorID != c.id || !near(r.TempC, c.tempC) {
				t.Fatalf("got %s %v, want %s %v", r.SensorID, r.TempC, c.id, c.tempC)
			}
		})
	}
	r, _ := ParseJSON([]byte(`{"id":"x","tempc":1,"hum":80,"batt":91,"volt":2.95}`), "", "mqtt", temp.C, now)
	if r.Humidity == nil || *r.Humidity != 80 || r.BatteryPct != 91 || r.BatteryMV != 2950 {
		t.Fatalf("extras %+v", r)
	}
	r, _ = ParseJSON([]byte(`{"id":"x","temperature":41}`), "", "mqtt", temp.F, now)
	if !near(r.TempC, 5) {
		t.Fatalf("default unit F: %v", r.TempC)
	}
	r, _ = ParseJSON([]byte(`{"id":"x","temp_c":1,"ts":1765108800000}`), "", "http", temp.C, now)
	if !r.Time.Equal(time.UnixMilli(1765108800000)) {
		t.Fatalf("ts %v", r.Time)
	}
	r, _ = ParseJSON([]byte(`{"id":"x","temp_c":1,"ts":"2099-01-01T00:00:00Z"}`), "", "http", temp.C, now)
	if !r.Time.Equal(now) {
		t.Fatalf("future ts not clamped: %v", r.Time)
	}
	if _, err := ParseJSON([]byte(`{"id":"x","rssi":-50}`), "", "mqtt", temp.C, now); !errors.Is(err, ErrNoTemperature) {
		t.Fatalf("err %v", err)
	}
	if _, err := ParseJSON([]byte(`{"temp_c":1}`), "", "mqtt", temp.C, now); err == nil {
		t.Fatal("no id accepted")
	}
	if _, err := ParseJSON([]byte(`[1]`), "", "mqtt", temp.C, now); err == nil {
		t.Fatal("array accepted")
	}
}

func TestParseBatch(t *testing.T) {
	rs, err := ParseBatch([]byte(`[{"id":"a","temp_c":1},{"id":"b","rssi":1},{"id":"c","temp_f":32}]`), "http", temp.C, now)
	if err != nil || len(rs) != 2 || rs[1].SensorID != "c" || !near(rs[1].TempC, 0) {
		t.Fatalf("%+v %v", rs, err)
	}
	rs, err = ParseBatch([]byte(`{"readings":[{"id":"a","temp_c":1}]}`), "http", temp.C, now)
	if err != nil || len(rs) != 1 {
		t.Fatalf("%+v %v", rs, err)
	}
	rs, err = ParseBatch([]byte(`{"id":"a","temp_c":1}`), "http", temp.C, now)
	if err != nil || len(rs) != 1 {
		t.Fatalf("%+v %v", rs, err)
	}
	if _, err := ParseBatch([]byte(`[{"temp_c":1}]`), "http", temp.C, now); err == nil {
		t.Fatal("want error for entries without ids")
	}
	if _, err := ParseBatch([]byte(`nope`), "http", temp.C, now); err == nil {
		t.Fatal("want error")
	}
}

func TestRuuviGatewayHTTP(t *testing.T) {
	body := `{"data":{"coordinates":"","timestamp":"1765108800","gw_mac":"AA:AA:AA:AA:AA:AA","tags":{
		"CB:B8:33:4C:88:4F":{"rssi":-65,"timestamp":"1765108790","data":"0201061BFF99040512FC5394C37C0004FFFC040CAC364200CDCBB8334C884F"},
		"11:22:33:44:55:66":{"rssi":-70,"timestamp":"1765108790","data":"02010603FF0000"}}}}`
	rs, err := ParseRuuviGatewayHTTP([]byte(body), now.Add(24*time.Hour))
	if err != nil || len(rs) != 1 {
		t.Fatalf("%+v %v", rs, err)
	}
	if rs[0].SensorID != "CB:B8:33:4C:88:4F" || !near(rs[0].TempC, 24.3) || rs[0].RSSI != -65 || rs[0].BatteryMV != 2977 || !rs[0].Time.Equal(time.Unix(1765108790, 0)) {
		t.Fatalf("%+v", rs[0])
	}
	if _, err := ParseRuuviGatewayHTTP([]byte(`{}`), now); err == nil {
		t.Fatal("want error")
	}
}

func TestRuuviStation(t *testing.T) {
	body := `{"deviceId":"phone","tags":[{"id":"CB:B8:33:4C:88:4F","name":"Walk-in","temperature":3.21,"humidity":80.5,"voltage":2.95,"rssi":-71,"updateAt":"2026-12-07T11:59:00+0000"},{"id":"x"}]}`
	rs, err := ParseRuuviStation([]byte(body), now)
	if err != nil || len(rs) != 1 {
		t.Fatalf("%+v %v", rs, err)
	}
	if !near(rs[0].TempC, 3.21) || rs[0].BatteryMV != 2950 || rs[0].Model != "RuuviTag" || !rs[0].Time.Equal(now) {
		t.Fatalf("%+v", rs[0])
	}
}

func TestParseMQTT(t *testing.T) {
	r, err := ParseMQTT("value", "esphome/kitchen/sensor/walkin/state", []byte(" 38.5 "), temp.F, now)
	if err != nil || r.SensorID != "esphome/kitchen/sensor/walkin" || !near(r.TempC, temp.FtoC(38.5)) {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := ParseMQTT("value", "x", []byte("on"), temp.C, now); err == nil {
		t.Fatal("non-number accepted")
	}
	r, err = ParseMQTT("theengs", "home/TheengsGateway/BTtoMQTT/A4C138123456", []byte(`{"tempc":3}`), temp.C, now)
	if err != nil || r.SensorID != "A4:C1:38:12:34:56" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := ParseMQTT("xml", "t", nil, temp.C, now); err == nil {
		t.Fatal("unknown format accepted")
	}
}

func TestSimulator(t *testing.T) {
	s := SimSensor{ID: "sim", BaseF: 37, SwingF: 0.8, DoorF: 6, BatteryMV: 3000}
	lo, hi := math.Inf(1), math.Inf(-1)
	for i := 0; i < 24*60; i++ {
		v := temp.CtoF(s.TempC(now.Add(time.Duration(i) * time.Minute)))
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	if lo < 35.5 || hi > 44 || hi < 38 {
		t.Fatalf("range %.1f–%.1f °F", lo, hi)
	}
	if a, b := s.TempC(now), s.TempC(now); a != b {
		t.Fatal("not repeatable")
	}
}

func TestNonFiniteNumbersRejected(t *testing.T) {
	r, err := ParseJSON([]byte(`{"id":"x","temp_c":1,"ts":"Infinity","battery_mv":"NaN"}`), "", "http", temp.C, now)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Time.Equal(now) || r.BatteryMV != 0 {
		t.Fatalf("time %v battery %d", r.Time, r.BatteryMV)
	}
	if _, err := ParseJSON([]byte(`{"id":"x","temp_c":"-Infinity"}`), "", "http", temp.C, now); err == nil {
		t.Fatal("infinite temperature accepted")
	}
}
