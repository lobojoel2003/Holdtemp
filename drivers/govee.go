// SPDX-License-Identifier: MIT

package drivers

import (
	"encoding/binary"
	"fmt"
)

// GoveeCompanyID is the manufacturer identifier Govee hygrometers advertise
// their readings under.
const GoveeCompanyID uint16 = 0xEC88

// DecodeGovee decodes Govee thermo-hygrometer manufacturer data (the bytes
// after the 0xEC88 identifier).
//
//   - 6 bytes: H5072, H5075, H5101, H5102, H5174, H5177. Temperature and
//     humidity are packed into one 24-bit number.
//   - 7 bytes: H5074. Little endian temperature and humidity in hundredths.
func DecodeGovee(d []byte) (Reading, error) {
	switch len(d) {
	case 6:
		r := newReading("Govee H5075 family", "govee-h5075")
		raw := uint32(d[1])<<16 | uint32(d[2])<<8 | uint32(d[3])
		neg := raw&0x800000 != 0
		raw &= 0x7FFFFF
		t := float64(raw/1000) / 10
		if neg {
			t = -t
		}
		r.TempC = t
		r.Humidity = float64(raw%1000) / 10
		r.BatteryPct = int(d[4] & 0x7F)
		return r, nil
	case 7:
		r := newReading("Govee H5074", "govee-h5074")
		r.TempC = round(float64(int16(binary.LittleEndian.Uint16(d[1:3])))/100, 2)
		r.Humidity = round(float64(binary.LittleEndian.Uint16(d[3:5]))/100, 2)
		r.BatteryPct = int(d[5])
		return r, nil
	}
	return Reading{}, fmt.Errorf("%w: govee payload of %d bytes", ErrUnsupported, len(d))
}
