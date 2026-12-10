// SPDX-License-Identifier: AGPL-3.0-or-later

package temp

import (
	"math"
	"testing"
)

func TestConversions(t *testing.T) {
	if ColdHoldMaxC != 5 || math.Abs(CtoF(HotHoldMinC)-135) > 1e-9 {
		t.Fatal(ColdHoldMaxC, HotHoldMinC)
	}
	for c, want := range map[float64]string{5: "41°F", FtoC(135): "135°F", -17.7778: "0°F", 3.333: "38°F"} {
		if got := Format(c, F); got != want {
			t.Errorf("Format(%v, F) = %q, want %q", c, got, want)
		}
	}
	if got := Format(57.2222, C); got != "57.2°C" {
		t.Fatal(got)
	}
	if got := Format(-0.01, C); got != "0°C" {
		t.Fatal(got)
	}
}

func TestParse(t *testing.T) {
	for in, want := range map[string]float64{"41F": 5, "5 °C": 5, "-18c": -18, "32°F": 0, "41 fahrenheit": 5} {
		got, err := Parse(in)
		if err != nil || math.Abs(got-want) > 1e-9 {
			t.Errorf("Parse(%q) = %v, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "41", "41K", "abcF"} {
		if _, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) accepted", in)
		}
	}
	if _, err := ParseUnit("kelvin"); err == nil {
		t.Fatal("kelvin accepted")
	}
}
