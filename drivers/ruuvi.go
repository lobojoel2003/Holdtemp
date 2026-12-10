// SPDX-License-Identifier: MIT

package drivers

import (
	"encoding/binary"
	"fmt"
)

// RuuviCompanyID is Ruuvi Innovations' Bluetooth SIG company identifier.
const RuuviCompanyID uint16 = 0x0499

// DecodeRuuvi decodes RuuviTag manufacturer data (the bytes after the 0x0499
// company identifier). Data formats 3 (RAWv1) and 5 (RAWv2) are supported.
func DecodeRuuvi(data []byte) (Reading, error) {
	if len(data) == 0 {
		return Reading{}, ErrUnsupported
	}
	switch data[0] {
	case 5:
		return decodeRuuviV5(data)
	case 3:
		return decodeRuuviV3(data)
	}
	return Reading{}, fmt.Errorf("%w: ruuvi data format %d", ErrUnsupported, data[0])
}

// decodeRuuviV5 implements data format 5 (RAWv2).
// https://docs.ruuvi.com/communication/bluetooth-advertisements/data-format-5-rawv2
func decodeRuuviV5(d []byte) (Reading, error) {
	if len(d) < 24 {
		return Reading{}, fmt.Errorf("%w: ruuvi v5 payload is %d bytes, want 24", ErrUnsupported, len(d))
	}
	r := newReading("RuuviTag", "ruuvi-v5")
	if t := int16(binary.BigEndian.Uint16(d[1:3])); uint16(t) != 0x8000 {
		r.TempC = round(float64(t)*0.005, 3)
	}
	if h := binary.BigEndian.Uint16(d[3:5]); h != 0xFFFF {
		r.Humidity = round(float64(h)*0.0025, 4)
	}
	if p := binary.BigEndian.Uint16(d[5:7]); p != 0xFFFF {
		r.Pressure = float64(p) + 50000
	}
	power := binary.BigEndian.Uint16(d[13:15])
	if mv := power >> 5; mv != 0x7FF {
		r.BatteryMV = int(mv) + 1600
	}
	if mac := d[18:24]; !allFF(mac) {
		r.MAC = macFromBytes(mac)
	}
	return r, nil
}

// decodeRuuviV3 implements data format 3 (RAWv1).
// https://docs.ruuvi.com/communication/bluetooth-advertisements/data-format-3-rawv1
func decodeRuuviV3(d []byte) (Reading, error) {
	if len(d) < 14 {
		return Reading{}, fmt.Errorf("%w: ruuvi v3 payload is %d bytes, want 14", ErrUnsupported, len(d))
	}
	r := newReading("RuuviTag", "ruuvi-v3")
	r.Humidity = float64(d[1]) * 0.5
	whole := float64(d[2] & 0x7F)
	frac := float64(d[3]) / 100
	t := whole + frac
	if d[2]&0x80 != 0 {
		t = -t
	}
	r.TempC = round(t, 2)
	r.Pressure = float64(binary.BigEndian.Uint16(d[4:6])) + 50000
	r.BatteryMV = int(binary.BigEndian.Uint16(d[12:14]))
	return r, nil
}

func allFF(b []byte) bool {
	for _, c := range b {
		if c != 0xFF {
			return false
		}
	}
	return true
}
