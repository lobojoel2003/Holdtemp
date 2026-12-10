// SPDX-License-Identifier: MIT

package drivers

import "fmt"

// SwitchBot service data UUIDs (current and legacy).
const (
	SwitchBotUUID       uint16 = 0xFD3D
	SwitchBotLegacyUUID uint16 = 0x0D00
)

// DecodeSwitchBot decodes SwitchBot Meter ('T') and Meter Plus ('i')
// service data.
func DecodeSwitchBot(d []byte) (Reading, error) {
	if len(d) < 6 {
		return Reading{}, fmt.Errorf("%w: switchbot payload of %d bytes", ErrUnsupported, len(d))
	}
	var model string
	switch d[0] & 0x7F {
	case 'T':
		model = "SwitchBot Meter"
	case 'i':
		model = "SwitchBot Meter Plus"
	default:
		return Reading{}, fmt.Errorf("%w: switchbot device type %q", ErrUnsupported, d[0]&0x7F)
	}
	r := newReading(model, "switchbot-meter")
	t := float64(d[4]&0x7F) + float64(d[3]&0x0F)/10
	if d[4]&0x80 == 0 {
		t = -t
	}
	r.TempC = round(t, 1)
	r.Humidity = float64(d[5] & 0x7F)
	r.BatteryPct = int(d[2] & 0x7F)
	return r, nil
}
