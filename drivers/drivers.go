// SPDX-License-Identifier: MIT

// Package drivers decodes the Bluetooth Low Energy advertisements of
// inexpensive, off-the-shelf temperature sensors.
//
// The package has no dependencies outside the standard library and does no
// radio work itself: a scanner (BlueZ, a Ruuvi Gateway, an ESP32, an MQTT
// bridge) hands it the manufacturer data or service data it heard, and the
// package returns a [Reading]. It is MIT licensed so that it can be reused
// in any project, separately from the AGPL-licensed Holdtemp hub.
//
// Supported formats:
//
//   - RuuviTag data formats 3 (RAWv1) and 5 (RAWv2)
//   - BTHome v2, unencrypted (Shelly BLU H&T, pvvx firmware in BTHome mode, …)
//   - Xiaomi LYWSD03MMC, MHO-C401 and CGG1 running the ATC1441 or pvvx
//     custom firmware (custom advertising formats)
//   - Govee H5072, H5075, H5101, H5102, H5174, H5177 and H5074
//   - SwitchBot Meter and Meter Plus
package drivers

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// ErrUnsupported is returned when a payload is not in a format this package
// understands.
var ErrUnsupported = errors.New("drivers: unsupported payload")

// Reading is one decoded measurement. Floating point fields that the sensor
// did not report, or reported as "invalid", are NaN; integer fields that were
// not reported are zero.
type Reading struct {
	// Model is a human readable sensor family, e.g. "RuuviTag".
	Model string `json:"model"`
	// Format names the wire format that was decoded, e.g. "ruuvi-v5".
	Format string `json:"format"`
	// MAC is the device address embedded in the payload, upper case and
	// colon separated, when the format carries one.
	MAC string `json:"mac,omitempty"`

	TempC      float64 `json:"temp_c"`
	Humidity   float64 `json:"humidity"` // relative humidity, %
	Pressure   float64 `json:"pressure"` // Pa
	BatteryMV  int     `json:"battery_mv,omitempty"`
	BatteryPct int     `json:"battery_pct,omitempty"`
}

// HasTemp reports whether the reading carries a valid temperature.
func (r Reading) HasTemp() bool { return !math.IsNaN(r.TempC) }

// HasHumidity reports whether the reading carries a valid humidity.
func (r Reading) HasHumidity() bool { return !math.IsNaN(r.Humidity) }

func newReading(model, format string) Reading {
	nan := math.NaN()
	return Reading{Model: model, Format: format, TempC: nan, Humidity: nan, Pressure: nan}
}

// Advertisement is the part of a BLE advertisement the decoders look at.
type Advertisement struct {
	// Address is the advertiser address as reported by the scanner.
	Address string
	// LocalName is the complete or shortened local name, if any.
	LocalName string
	// ManufacturerData maps a Bluetooth SIG company identifier to the bytes
	// that follow it.
	ManufacturerData map[uint16][]byte
	// ServiceData maps a 16-bit service UUID to the bytes that follow it.
	ServiceData map[uint16][]byte
}

// Decode tries every supported format against an advertisement and returns
// the first reading that carries a temperature.
func Decode(ad Advertisement) (Reading, bool) {
	if d, ok := ad.ManufacturerData[RuuviCompanyID]; ok {
		if r, err := DecodeRuuvi(d); err == nil && r.HasTemp() {
			return r, true
		}
	}
	if d, ok := ad.ServiceData[BTHomeUUID]; ok {
		if r, err := DecodeBTHome(d); err == nil && r.HasTemp() {
			return r, true
		}
	}
	if d, ok := ad.ServiceData[EnvironmentalSensingUUID]; ok {
		if r, err := DecodeXiaomiCustom(d); err == nil && r.HasTemp() {
			return r, true
		}
	}
	if d, ok := ad.ManufacturerData[GoveeCompanyID]; ok {
		if r, err := DecodeGovee(d); err == nil && r.HasTemp() {
			return r, true
		}
	}
	for _, uuid := range []uint16{SwitchBotUUID, SwitchBotLegacyUUID} {
		if d, ok := ad.ServiceData[uuid]; ok {
			if r, err := DecodeSwitchBot(d); err == nil && r.HasTemp() {
				return r, true
			}
		}
	}
	return Reading{}, false
}

// ParseAdvertisement splits a raw advertisement or scan response (a sequence
// of length-type-value AD structures) into an [Advertisement]. Gateways such
// as the Ruuvi Gateway forward advertisements in this raw form.
func ParseAdvertisement(raw []byte) (Advertisement, error) {
	ad := Advertisement{
		ManufacturerData: map[uint16][]byte{},
		ServiceData:      map[uint16][]byte{},
	}
	for i := 0; i < len(raw); {
		n := int(raw[i])
		if n == 0 { // padding
			break
		}
		if i+1+n > len(raw) {
			return ad, fmt.Errorf("drivers: AD structure at offset %d overruns payload", i)
		}
		typ, val := raw[i+1], raw[i+2:i+1+n]
		switch typ {
		case 0x08, 0x09: // shortened / complete local name
			ad.LocalName = string(val)
		case 0x16: // service data, 16-bit UUID
			if len(val) >= 2 {
				ad.ServiceData[uint16(val[0])|uint16(val[1])<<8] = append([]byte(nil), val[2:]...)
			}
		case 0xFF: // manufacturer specific data
			if len(val) >= 2 {
				ad.ManufacturerData[uint16(val[0])|uint16(val[1])<<8] = append([]byte(nil), val[2:]...)
			}
		}
		i += 1 + n
	}
	return ad, nil
}

// NormalizeMAC returns a MAC address in upper case, colon separated form.
// Inputs may use colons, dashes or no separators at all. Anything that is
// not a MAC address (such as "walk-in-probe") is returned trimmed but
// otherwise unchanged.
func NormalizeMAC(s string) string {
	s = strings.TrimSpace(s)
	h := strings.ToUpper(strings.NewReplacer(":", "", "-", "").Replace(s))
	if len(h) != 12 || (len(s) != 12 && len(s) != 17) {
		return s
	}
	for _, c := range h {
		if (c < '0' || c > '9') && (c < 'A' || c > 'F') {
			return s
		}
	}
	var b strings.Builder
	for i := 0; i < 12; i += 2 {
		if i > 0 {
			b.WriteByte(':')
		}
		b.WriteString(h[i : i+2])
	}
	return b.String()
}

func macFromBytes(b []byte) string {
	var s strings.Builder
	for i, c := range b {
		if i > 0 {
			s.WriteByte(':')
		}
		fmt.Fprintf(&s, "%02X", c)
	}
	return s.String()
}

func round(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}
