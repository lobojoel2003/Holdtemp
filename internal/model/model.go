// SPDX-License-Identifier: AGPL-3.0-or-later

// Package model holds the records Holdtemp keeps. Temperatures are in °C.
package model

import (
	"time"

	"github.com/lobojoel2003/holdtemp/internal/temp"
)

// Unit kinds.
const (
	KindCooler     = "cooler"
	KindFreezer    = "freezer"
	KindHotHolding = "hot_holding"
	KindAmbient    = "ambient"
	KindOther      = "other"
)

// Unit is a cooler, freezer, hot-holding well or other place food is held.
type Unit struct {
	ID         int64     `json:"id"`
	Slug       string    `json:"slug"`
	Name       string    `json:"name"`
	Kind       string    `json:"kind"`
	SensorID   string    `json:"sensor_id"`
	MinC       *float64  `json:"min_c"`
	MaxC       *float64  `json:"max_c"`
	AlertDelay int64     `json:"alert_delay_s"` // seconds out of range before alarming
	CheckEvery int64     `json:"check_every_s"` // manual check reminder; 0 = off
	Position   int       `json:"position"`
	Archived   bool      `json:"archived"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// DefaultLimits returns the Food Code based limits for a unit kind.
func DefaultLimits(kind string) (minC, maxC *float64) {
	f := func(v float64) *float64 { return &v }
	switch kind {
	case KindCooler:
		return nil, f(temp.ColdHoldMaxC)
	case KindFreezer:
		return nil, f(temp.FreezerMaxC)
	case KindHotHolding:
		return f(temp.HotHoldMinC), nil
	}
	return nil, nil
}

// DefaultAlertDelay returns a sensible alarm delay for a unit kind.
func DefaultAlertDelay(kind string) time.Duration {
	switch kind {
	case KindFreezer:
		return 45 * time.Minute
	case KindHotHolding:
		return 15 * time.Minute
	}
	return 30 * time.Minute
}

const eps = 1e-9

// Excursion reports whether t is outside the unit's limits, and which way.
func (u *Unit) Excursion(t float64) (out bool, kind string) {
	if u.MaxC != nil && t > *u.MaxC+eps {
		return true, AlertHigh
	}
	if u.MinC != nil && t < *u.MinC-eps {
		return true, AlertLow
	}
	return false, ""
}

// Clear reports whether t is back inside the limits by the hysteresis
// margin, so that an alarm can be cleared without flapping.
func (u *Unit) Clear(t float64) bool {
	if u.MaxC != nil && t > *u.MaxC-temp.HysteresisC+eps {
		return false
	}
	if u.MinC != nil && t < *u.MinC+temp.HysteresisC-eps {
		return false
	}
	return true
}

// Sensor is a device that has reported readings.
type Sensor struct {
	ID         string    `json:"id"`
	Model      string    `json:"model"`
	Label      string    `json:"label"`
	Source     string    `json:"source"`
	FirstSeen  time.Time `json:"first_seen"`
	LastSeen   time.Time `json:"last_seen"`
	LastTempC  *float64  `json:"last_temp_c"`
	Humidity   *float64  `json:"humidity"`
	BatteryMV  int       `json:"battery_mv"`
	BatteryPct int       `json:"battery_pct"`
	RSSI       int       `json:"rssi"`
	OffsetC    float64   `json:"offset_c"` // calibration offset added to readings
	Ignored    bool      `json:"ignored"`
}

// Reading is one measurement as it enters the hub.
type Reading struct {
	SensorID   string    `json:"sensor_id"`
	Model      string    `json:"model,omitempty"`
	Source     string    `json:"source,omitempty"` // ble, mqtt, http, simulator
	Time       time.Time `json:"ts"`
	TempC      float64   `json:"temp_c"`
	Humidity   *float64  `json:"humidity,omitempty"`
	BatteryMV  int       `json:"battery_mv,omitempty"`
	BatteryPct int       `json:"battery_pct,omitempty"`
	RSSI       int       `json:"rssi,omitempty"`
}

// Point is a bucket of readings for charts: min, max and mean.
type Point struct {
	Time time.Time `json:"t"`
	Min  float64   `json:"min"`
	Max  float64   `json:"max"`
	Avg  float64   `json:"avg"`
}

// Check kinds.
const (
	CheckHotHold   = "hot_hold"
	CheckColdHold  = "cold_hold"
	CheckReheat    = "reheat"
	CheckReceiving = "receiving"
	CheckOther     = "other"
)

// CheckLimits returns the limits a manual check kind is judged against when
// it is not taken on a unit.
func CheckLimits(kind string) (minC, maxC *float64) {
	f := func(v float64) *float64 { return &v }
	switch kind {
	case CheckHotHold:
		return f(temp.HotHoldMinC), nil
	case CheckColdHold, CheckReceiving:
		return nil, f(temp.ColdHoldMaxC)
	case CheckReheat:
		return f(temp.ReheatMinC), nil
	}
	return nil, nil
}

// Check is a manual probe reading logged by staff.
type Check struct {
	ID     int64     `json:"id"`
	UnitID *int64    `json:"unit_id"`
	Item   string    `json:"item"`
	Kind   string    `json:"kind"`
	Time   time.Time `json:"ts"`
	TempC  float64   `json:"temp_c"`
	MinC   *float64  `json:"min_c"`
	MaxC   *float64  `json:"max_c"`
	OK     bool      `json:"ok"`
	Staff  string    `json:"staff"`
	Action string    `json:"action"`
	Note   string    `json:"note"`
}

// Cooling profiles.
const (
	ProfileCooked  = "cooked"  // 135→70 °F in 2 h, →41 °F in 6 h total
	ProfileAmbient = "ambient" // room-temperature ingredients →41 °F in 4 h
)

// Cooling batch statuses.
const (
	BatchActive    = "active"
	BatchPassed    = "passed"
	BatchFailed    = "failed"
	BatchDiscarded = "discarded"
)

// Batch is one pot, pan or tray going through the cooling wizard.
type Batch struct {
	ID         int64      `json:"id"`
	Item       string     `json:"item"`
	Profile    string     `json:"profile"`
	StartedAt  time.Time  `json:"started_at"`
	StartTempC float64    `json:"start_temp_c"`
	SensorID   string     `json:"sensor_id"`
	Staff      string     `json:"staff"`
	Status     string     `json:"status"`
	Stage1At   *time.Time `json:"stage1_at"`
	Stage2At   *time.Time `json:"stage2_at"`
	FailStage  int        `json:"fail_stage"`
	EndedAt    *time.Time `json:"ended_at"`
	Action     string     `json:"action"`
	Note       string     `json:"note"`
	NudgedAt   *time.Time `json:"-"`
	Warned     int        `json:"-"` // bit per stage warned about
	LastTempC  *float64   `json:"last_temp_c"`
	LastTempAt *time.Time `json:"last_temp_at"`
}

// CoolingPoint is one temperature in a batch's log.
type CoolingPoint struct {
	ID      int64     `json:"id"`
	BatchID int64     `json:"batch_id"`
	Time    time.Time `json:"ts"`
	TempC   float64   `json:"temp_c"`
	Staff   string    `json:"staff"`
	Source  string    `json:"source"` // manual or sensor
}

// Alert kinds.
const (
	AlertHigh    = "high"
	AlertLow     = "low"
	AlertOffline = "offline"
	AlertBattery = "battery"
	AlertCooling = "cooling"
)

// Alert severities (also notification event names).
const (
	SevCritical = "critical"
	SevWarning  = "warning"
	SevInfo     = "info"
)

// Alert is an alarm on a unit or cooling batch.
type Alert struct {
	ID             int64      `json:"id"`
	UnitID         *int64     `json:"unit_id"`
	BatchID        *int64     `json:"batch_id"`
	Kind           string     `json:"kind"`
	Severity       string     `json:"severity"`
	StartedAt      time.Time  `json:"started_at"`
	ResolvedAt     *time.Time `json:"resolved_at"`
	AckedAt        *time.Time `json:"acked_at"`
	AckedBy        string     `json:"acked_by"`
	PeakC          *float64   `json:"peak_c"`
	LastNotifiedAt *time.Time `json:"-"`
	NotifyCount    int        `json:"notify_count"`
	Action         string     `json:"action"`
	Detail         string     `json:"detail"` // item, sensor or reason, set by the hub
	Note           string     `json:"note"`   // what staff wrote when acknowledging
}

// Open reports whether the alert is unresolved.
func (a *Alert) Open() bool { return a.ResolvedAt == nil }
