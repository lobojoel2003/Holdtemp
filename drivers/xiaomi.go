// SPDX-License-Identifier: MIT

package drivers

import (
	"encoding/binary"
	"fmt"
)

// EnvironmentalSensingUUID is the 16-bit service UUID that the ATC1441 and
// pvvx custom firmwares for Xiaomi thermometers advertise under.
const EnvironmentalSensingUUID uint16 = 0x181A

// DecodeXiaomiCustom decodes the custom advertising formats of the ATC1441
// (13 bytes) and pvvx (15 bytes) firmwares for Xiaomi LYWSD03MMC, MHO-C401,
// CGG1 and similar thermometers. Pass the service data that follows the
// 0x181A UUID. (Newer pvvx releases can also advertise BTHome v2, which
// [DecodeBTHome] handles.)
func DecodeXiaomiCustom(d []byte) (Reading, error) {
	switch len(d) {
	case 13: // ATC1441: big endian, MAC in normal order
		r := newReading("Xiaomi (ATC1441 firmware)", "atc1441")
		r.MAC = macFromBytes(d[0:6])
		r.TempC = round(float64(int16(binary.BigEndian.Uint16(d[6:8])))*0.1, 1)
		r.Humidity = float64(d[8])
		r.BatteryPct = int(d[9])
		r.BatteryMV = int(binary.BigEndian.Uint16(d[10:12]))
		return r, nil
	case 15: // pvvx custom: little endian, MAC reversed
		r := newReading("Xiaomi (pvvx firmware)", "pvvx")
		mac := make([]byte, 6)
		for i := range mac {
			mac[i] = d[5-i]
		}
		r.MAC = macFromBytes(mac)
		r.TempC = round(float64(int16(binary.LittleEndian.Uint16(d[6:8])))*0.01, 2)
		r.Humidity = round(float64(binary.LittleEndian.Uint16(d[8:10]))*0.01, 2)
		r.BatteryMV = int(binary.LittleEndian.Uint16(d[10:12]))
		r.BatteryPct = int(d[12])
		return r, nil
	}
	return Reading{}, fmt.Errorf("%w: 0x181A payload of %d bytes", ErrUnsupported, len(d))
}
