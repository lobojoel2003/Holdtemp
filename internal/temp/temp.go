// SPDX-License-Identifier: AGPL-3.0-or-later

// Package temp holds temperature conversions and the FDA Food Code limits
// Holdtemp checks against. Temperatures are stored in degrees Celsius
// throughout; the Fahrenheit limits below are converted exactly so that a
// limit entered as 41 °F displays as 41 °F again.
package temp

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Unit is a display unit: "F" or "C".
type Unit string

const (
	F Unit = "F"
	C Unit = "C"
)

// ParseUnit accepts F, C, °F, °C, fahrenheit and celsius (any case).
func ParseUnit(s string) (Unit, error) {
	switch strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(s), "°")) {
	case "F", "FAHRENHEIT":
		return F, nil
	case "C", "CELSIUS":
		return C, nil
	}
	return "", fmt.Errorf("unknown temperature unit %q (want F or C)", s)
}

// FtoC converts Fahrenheit to Celsius.
func FtoC(f float64) float64 { return (f - 32) * 5 / 9 }

// CtoF converts Celsius to Fahrenheit.
func CtoF(c float64) float64 { return c*9/5 + 32 }

// ToC converts a value in unit u to Celsius.
func ToC(v float64, u Unit) float64 {
	if u == F {
		return FtoC(v)
	}
	return v
}

// FromC converts a Celsius value to unit u.
func FromC(c float64, u Unit) float64 {
	if u == F {
		return CtoF(c)
	}
	return c
}

// Format renders a Celsius value in unit u with one decimal, e.g. "41.0°F".
// Whole numbers drop the decimal: "41°F".
func Format(c float64, u Unit) string {
	v := math.Round(FromC(c, u)*10) / 10
	s := strconv.FormatFloat(v, 'f', 1, 64)
	s = strings.TrimSuffix(s, ".0")
	if s == "-0" {
		s = "0"
	}
	return s + "°" + string(u)
}

// Parse reads a temperature with a unit suffix ("41F", "5 °C", "-18c") and
// returns it in Celsius.
func Parse(s string) (float64, error) {
	t := strings.TrimSpace(s)
	if t == "" {
		return 0, fmt.Errorf("empty temperature")
	}
	i := len(t)
	for i > 0 && !(t[i-1] >= '0' && t[i-1] <= '9') && t[i-1] != '.' {
		i--
	}
	num, unit := strings.TrimSpace(t[:i]), strings.TrimSpace(t[i:])
	if unit == "" {
		return 0, fmt.Errorf("temperature %q needs a unit, e.g. 41F or 5C", s)
	}
	u, err := ParseUnit(unit)
	if err != nil {
		return 0, err
	}
	v, err := strconv.ParseFloat(num, 64)
	if err != nil {
		return 0, fmt.Errorf("bad temperature %q", s)
	}
	return ToC(v, u), nil
}

// FDA Food Code limits, in Celsius (converted from the Fahrenheit values).
var (
	ColdHoldMaxC = FtoC(41)  // 3-501.16(A)(2): 41 °F or less
	HotHoldMinC  = FtoC(135) // 3-501.16(A)(1): 135 °F or above
	CoolStage1C  = FtoC(70)  // 3-501.14(A)(1): to 70 °F within 2 hours
	CoolStage2C  = FtoC(41)  // 3-501.14(A)(2): to 41 °F within 6 hours total
	ReheatMinC   = FtoC(165) // 3-403.11(A): reheat to 165 °F
	FreezerMaxC  = FtoC(0)   // common practice: 0 °F or below
	HysteresisC  = 0.5       // margin, in °C, needed to clear an alarm
)
