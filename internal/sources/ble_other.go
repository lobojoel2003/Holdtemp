// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package sources

import (
	"context"
	"errors"

	"github.com/lobojoel2003/holdtemp/internal/model"
)

// BLESupported reports whether this build can scan for BLE sensors.
const BLESupported = false

// ScanBLE is only available on Linux (BlueZ). On other systems, run
// `holdtemp collect` on a Raspberry Pi, or use a gateway over MQTT or HTTP.
func ScanBLE(ctx context.Context, adapterID string, allow []string, emit func(model.Reading)) error {
	return errors.New("BLE scanning needs Linux with BlueZ; use a Raspberry Pi collector or an MQTT/HTTP gateway")
}
