// SPDX-License-Identifier: MIT

package drivers

import (
	"encoding/hex"
	"errors"
	"math"
	"testing"
)

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// Official vectors from docs.ruuvi.com.
func TestRuuviV5(t *testing.T) {
	cases := []struct {
		name               string
		hex                string
		temp, hum, press   float64
		batteryMV          int
		mac                string
		wantTemp, wantHum  bool
		wantPress, wantMAC bool
	}{
		{"valid", "0512FC5394C37C0004FFFC040CAC364200CDCBB8334C884F", 24.3, 53.49, 100044, 2977, "CB:B8:33:4C:88:4F", true, true, true, true},
		{"maximum", "057FFFFFFEFFFE7FFF7FFF7FFFFFDEFEFFFECBB8334C884F", 163.835, 163.835, 115534, 3646, "CB:B8:33:4C:88:4F", true, true, true, true},
		{"minimum", "058001000000008001800180010000000000CBB8334C884F", -163.835, 0, 50000, 1600, "CB:B8:33:4C:88:4F", true, true, true, true},
		{"invalid", "058000FFFFFFFF800080008000FFFFFFFFFFFFFFFFFFFFFF", 0, 0, 0, 0, "", false, false, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, err := DecodeRuuvi(mustHex(t, c.hex))
			if err != nil {
				t.Fatal(err)
			}
			if r.HasTemp() != c.wantTemp || (c.wantTemp && !near(r.TempC, c.temp)) {
				t.Errorf("temp = %v, want %v (valid=%v)", r.TempC, c.temp, c.wantTemp)
			}
			if r.HasHumidity() != c.wantHum || (c.wantHum && !near(r.Humidity, c.hum)) {
				t.Errorf("humidity = %v, want %v", r.Humidity, c.hum)
			}
			if math.IsNaN(r.Pressure) == c.wantPress || (c.wantPress && !near(r.Pressure, c.press)) {
				t.Errorf("pressure = %v, want %v", r.Pressure, c.press)
			}
			if r.BatteryMV != c.batteryMV {
				t.Errorf("battery = %d, want %d", r.BatteryMV, c.batteryMV)
			}
			if (r.MAC != "") != c.wantMAC || r.MAC != c.mac {
				t.Errorf("mac = %q, want %q", r.MAC, c.mac)
			}
			if r.Format != "ruuvi-v5" {
				t.Errorf("format = %q", r.Format)
			}
		})
	}
}

func TestRuuviV3(t *testing.T) {
	r, err := DecodeRuuvi(mustHex(t, "03291A1ECE1EFC18F94202CA0B53"))
	if err != nil {
		t.Fatal(err)
	}
	if !near(r.TempC, 26.3) || !near(r.Humidity, 20.5) || !near(r.Pressure, 102766) || r.BatteryMV != 2899 {
		t.Fatalf("got %+v", r)
	}
	// Negative temperature: sign bit set on the integer byte.
	r, err = DecodeRuuvi(mustHex(t, "0350811ECE1EFC18F94202CA0B53"))
	if err != nil {
		t.Fatal(err)
	}
	if !near(r.TempC, -1.3) {
		t.Fatalf("temp = %v, want -1.3", r.TempC)
	}
}

func TestRuuviErrors(t *testing.T) {
	for _, in := range []string{"", "04", "0512FC", "0329"} {
		b, _ := hex.DecodeString(in)
		if _, err := DecodeRuuvi(b); !errors.Is(err, ErrUnsupported) {
			t.Errorf("DecodeRuuvi(%q) err = %v, want ErrUnsupported", in, err)
		}
	}
}

func TestBTHome(t *testing.T) {
	// device info v2, packet id 1, battery 100 %, 25.06 °C, 50.55 %, 3.1 V
	r, err := DecodeBTHome(mustHex(t, "4000010164"+"02CA09"+"03BF13"+"0C1E0C"))
	if err != nil {
		t.Fatal(err)
	}
	if !near(r.TempC, 25.06) || !near(r.Humidity, 50.55) || r.BatteryPct != 100 || r.BatteryMV != 3102 {
		t.Fatalf("got %+v", r)
	}
	// 0.1 °C resolution temperature (0x45) and 1 % humidity (0x2E), negative.
	r, err = DecodeBTHome(mustHex(t, "40"+"2E32"+"45CEFF"))
	if err != nil {
		t.Fatal(err)
	}
	if !near(r.TempC, -5.0) || !near(r.Humidity, 50) {
		t.Fatalf("got %+v", r)
	}
	// Unknown object after the temperature: keep the temperature.
	r, err = DecodeBTHome(mustHex(t, "40"+"02CA09"+"EE0102"))
	if err != nil || !near(r.TempC, 25.06) {
		t.Fatalf("got %+v, %v", r, err)
	}
	if _, err := DecodeBTHome(mustHex(t, "41"+"02CA09")); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("encrypted payload: err = %v", err)
	}
	if _, err := DecodeBTHome(mustHex(t, "20"+"02CA09")); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("v1 payload: err = %v", err)
	}
}

func TestXiaomiCustom(t *testing.T) {
	r, err := DecodeXiaomiCustom(mustHex(t, "563412"+"38C1A4"+"6908"+"D711"+"860B"+"55"+"10"+"04"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Format != "pvvx" || r.MAC != "A4:C1:38:12:34:56" || !near(r.TempC, 21.53) || !near(r.Humidity, 45.67) || r.BatteryMV != 2950 || r.BatteryPct != 85 {
		t.Fatalf("pvvx got %+v", r)
	}
	r, err = DecodeXiaomiCustom(mustHex(t, "A4C138123456"+"FFE0"+"2D"+"55"+"0B86"+"10"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Format != "atc1441" || r.MAC != "A4:C1:38:12:34:56" || !near(r.TempC, -3.2) || !near(r.Humidity, 45) || r.BatteryMV != 2950 || r.BatteryPct != 85 {
		t.Fatalf("atc got %+v", r)
	}
	if _, err := DecodeXiaomiCustom(make([]byte, 10)); !errors.Is(err, ErrUnsupported) {
		t.Fatal("want ErrUnsupported for short payload")
	}
}

func TestGovee(t *testing.T) {
	r, err := DecodeGovee(mustHex(t, "0003519E6400"))
	if err != nil {
		t.Fatal(err)
	}
	if !near(r.TempC, 21.7) || !near(r.Humidity, 50.2) || r.BatteryPct != 100 {
		t.Fatalf("got %+v", r)
	}
	r, err = DecodeGovee(mustHex(t, "0080D0CA5A00"))
	if err != nil {
		t.Fatal(err)
	}
	if !near(r.TempC, -5.3) || !near(r.Humidity, 45.0) || r.BatteryPct != 90 {
		t.Fatalf("negative got %+v", r)
	}
	r, err = DecodeGovee(mustHex(t, "00"+"1A08"+"D711"+"50"+"02"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Format != "govee-h5074" || !near(r.TempC, 20.74) || !near(r.Humidity, 45.67) || r.BatteryPct != 80 {
		t.Fatalf("h5074 got %+v", r)
	}
}

func TestSwitchBot(t *testing.T) {
	r, err := DecodeSwitchBot(mustHex(t, "5400640596"+"2D"))
	if err != nil {
		t.Fatal(err)
	}
	if !near(r.TempC, 22.5) || !near(r.Humidity, 45) || r.BatteryPct != 100 {
		t.Fatalf("got %+v", r)
	}
	r, err = DecodeSwitchBot(mustHex(t, "6900500305"+"3C"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Model != "SwitchBot Meter Plus" || !near(r.TempC, -5.3) {
		t.Fatalf("got %+v", r)
	}
	if _, err := DecodeSwitchBot(mustHex(t, "4800640596"+"2D")); !errors.Is(err, ErrUnsupported) {
		t.Fatal("want ErrUnsupported for a bot")
	}
}

func TestParseAdvertisementAndDecode(t *testing.T) {
	raw := mustHex(t, "0201061BFF99040512FC5394C37C0004FFFC040CAC364200CDCBB8334C884F")
	ad, err := ParseAdvertisement(raw)
	if err != nil {
		t.Fatal(err)
	}
	r, ok := Decode(ad)
	if !ok || !near(r.TempC, 24.3) || r.MAC != "CB:B8:33:4C:88:4F" {
		t.Fatalf("got %+v ok=%v", r, ok)
	}

	// Service data + local name.
	raw = mustHex(t, "0201060B16D2FC4000010164"+"02CA09"+"0709"+"53424854"+"2D31")
	ad, err = ParseAdvertisement(raw)
	if err != nil {
		t.Fatal(err)
	}
	if ad.LocalName != "SBHT-1" {
		t.Fatalf("name = %q", ad.LocalName)
	}
	if r, ok := Decode(ad); !ok || !near(r.TempC, 25.06) {
		t.Fatalf("bthome via Decode: %+v %v", r, ok)
	}

	if _, err := ParseAdvertisement(mustHex(t, "0501")); err == nil {
		t.Fatal("want error for truncated AD structure")
	}
	if _, ok := Decode(Advertisement{}); ok {
		t.Fatal("empty advertisement decoded")
	}
}

func TestNormalizeMAC(t *testing.T) {
	for in, want := range map[string]string{
		"cb:b8:33:4c:88:4f":  "CB:B8:33:4C:88:4F",
		"CBB8334C884F":       "CB:B8:33:4C:88:4F",
		"cb-b8-33-4c-88-4f":  "CB:B8:33:4C:88:4F",
		" walk-in ":          "walk-in",
		"zzb8334c884f":       "zzb8334c884f",
		"ab-cd-ef-ab-cd-ef-": "ab-cd-ef-ab-cd-ef-",
	} {
		if got := NormalizeMAC(in); got != want {
			t.Errorf("NormalizeMAC(%q) = %q, want %q", in, got, want)
		}
	}
}

func FuzzParseAndDecode(f *testing.F) {
	f.Add(mustHexF("0201061BFF99040512FC5394C37C0004FFFC040CAC364200CDCBB8334C884F"))
	f.Add(mustHexF("0201060B16D2FC400001016402CA09"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		ad, err := ParseAdvertisement(raw)
		if err != nil {
			return
		}
		Decode(ad) // must not panic
	})
}

func mustHexF(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}
