// SPDX-License-Identifier: MIT

package drivers

import (
	"encoding/binary"
	"fmt"
)

// BTHomeUUID is the 16-bit service UUID BTHome v2 advertises under.
const BTHomeUUID uint16 = 0xFCD2

// bthomeSizes gives the payload size of BTHome v2 object IDs, so that objects
// this package does not use can be skipped. Objects are ordered by ID in an
// advertisement; parsing stops at the first unknown ID.
var bthomeSizes = map[byte]int{
	0x00: 1, 0x01: 1, 0x02: 2, 0x03: 2, 0x04: 3, 0x05: 3, 0x06: 2, 0x07: 2,
	0x08: 2, 0x09: 1, 0x0A: 3, 0x0B: 3, 0x0C: 2, 0x0D: 2, 0x0E: 2, 0x0F: 1,
	0x10: 1, 0x11: 1, 0x12: 2, 0x13: 2, 0x14: 2, 0x15: 1, 0x16: 1, 0x17: 1,
	0x18: 1, 0x19: 1, 0x1A: 1, 0x1B: 1, 0x1C: 1, 0x1D: 1, 0x1E: 1, 0x1F: 1,
	0x20: 1, 0x21: 1, 0x22: 1, 0x23: 1, 0x24: 1, 0x25: 1, 0x26: 1, 0x27: 1,
	0x28: 1, 0x29: 1, 0x2A: 1, 0x2B: 1, 0x2C: 1, 0x2D: 1, 0x2E: 1, 0x2F: 1,
	0x3A: 1, 0x3C: 2, 0x3D: 2, 0x3E: 4, 0x3F: 2, 0x40: 2, 0x41: 2, 0x42: 3,
	0x43: 2, 0x44: 2, 0x45: 2, 0x46: 1, 0x47: 2, 0x48: 2, 0x49: 2, 0x4A: 2,
	0x4B: 3, 0x4C: 4, 0x4D: 4, 0x4E: 4, 0x4F: 4, 0x50: 4, 0x51: 2, 0x52: 2,
	0x55: 4, 0x56: 2, 0x57: 1, 0x58: 1, 0x59: 1, 0x5A: 2, 0x5B: 4, 0x5C: 4,
	0x5D: 2, 0x5E: 2, 0x5F: 2, 0x60: 1, 0xF0: 2, 0xF1: 4, 0xF2: 3,
}

// DecodeBTHome decodes an unencrypted BTHome v2 service data payload (the
// bytes after the 0xFCD2 UUID). Encrypted payloads are rejected.
// https://bthome.io/format/
func DecodeBTHome(d []byte) (Reading, error) {
	if len(d) < 1 {
		return Reading{}, ErrUnsupported
	}
	info := d[0]
	if info&0x01 != 0 {
		return Reading{}, fmt.Errorf("%w: encrypted BTHome payload", ErrUnsupported)
	}
	if v := info >> 5; v != 2 {
		return Reading{}, fmt.Errorf("%w: BTHome version %d", ErrUnsupported, v)
	}
	r := newReading("BTHome", "bthome-v2")
	for i := 1; i < len(d); {
		id := d[i]
		var n int
		switch id {
		case 0x53, 0x54: // text, raw: length prefixed
			if i+1 >= len(d) {
				return r, nil
			}
			n = 1 + int(d[i+1])
		default:
			var ok bool
			if n, ok = bthomeSizes[id]; !ok {
				return r, nil // unknown object: keep what was decoded so far
			}
		}
		if i+1+n > len(d) {
			return r, nil
		}
		v := d[i+1 : i+1+n]
		switch id {
		case 0x01:
			r.BatteryPct = int(v[0])
		case 0x02:
			r.TempC = round(float64(int16(binary.LittleEndian.Uint16(v)))*0.01, 2)
		case 0x03:
			r.Humidity = round(float64(binary.LittleEndian.Uint16(v))*0.01, 2)
		case 0x04:
			r.Pressure = round(float64(uint32(v[0])|uint32(v[1])<<8|uint32(v[2])<<16)*0.01*100, 1) // hPa → Pa
		case 0x0C:
			r.BatteryMV = int(binary.LittleEndian.Uint16(v))
		case 0x2E:
			r.Humidity = float64(v[0])
		case 0x45:
			r.TempC = round(float64(int16(binary.LittleEndian.Uint16(v)))*0.1, 1)
		case 0x57:
			r.TempC = float64(int8(v[0]))
		}
		i += 1 + n
	}
	return r, nil
}
