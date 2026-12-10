// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package sources

import (
	"context"
	"fmt"
	"time"

	"tinygo.org/x/bluetooth"

	"github.com/lobojoel2003/holdtemp/drivers"
	"github.com/lobojoel2003/holdtemp/internal/model"
)

// BLESupported reports whether this build can scan for BLE sensors.
const BLESupported = true

// ScanBLE listens for sensor advertisements through BlueZ until ctx is done
// and passes every decoded reading to emit. allow, if not empty, limits
// which addresses are kept.
func ScanBLE(ctx context.Context, adapterID string, allow []string, emit func(model.Reading)) error {
	adapter := bluetooth.DefaultAdapter
	if adapterID != "" && adapterID != "hci0" {
		adapter = bluetooth.NewAdapter(adapterID)
	}
	if err := adapter.Enable(); err != nil {
		return fmt.Errorf("bluetooth adapter %s: %w (is bluetoothd running and the adapter powered on?)", adapterID, err)
	}
	allowed := map[string]bool{}
	for _, a := range allow {
		allowed[drivers.NormalizeMAC(a)] = true
	}
	go func() {
		<-ctx.Done()
		adapter.StopScan()
	}()
	err := adapter.Scan(func(_ *bluetooth.Adapter, res bluetooth.ScanResult) {
		ad := drivers.Advertisement{
			Address:          res.Address.String(),
			LocalName:        res.LocalName(),
			ManufacturerData: map[uint16][]byte{},
			ServiceData:      map[uint16][]byte{},
		}
		for _, m := range res.ManufacturerData() {
			ad.ManufacturerData[m.CompanyID] = append([]byte(nil), m.Data...)
		}
		for _, s := range res.ServiceData() {
			if s.UUID.Is16Bit() {
				ad.ServiceData[s.UUID.Get16Bit()] = append([]byte(nil), s.Data...)
			}
		}
		d, ok := drivers.Decode(ad)
		if !ok {
			return
		}
		r := FromDriver(d, ad.Address, "ble", int(res.RSSI), time.Now())
		if len(allowed) > 0 && !allowed[r.SensorID] && !allowed[drivers.NormalizeMAC(ad.Address)] {
			return
		}
		emit(r)
	})
	if ctx.Err() != nil {
		return nil
	}
	return err
}
