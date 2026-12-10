// SPDX-License-Identifier: AGPL-3.0-or-later

package i18n

import (
	"regexp"
	"sort"
	"testing"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/temp"
)

var placeholder = regexp.MustCompile(`\{[a-z0-9]+\}`)

func TestCatalogComplete(t *testing.T) {
	for _, lang := range Languages {
		for _, key := range Keys() {
			if !Has(lang, key) {
				t.Errorf("%s: missing %q", lang, key)
				continue
			}
			want := placeholders(catalog["en"][key])
			got := placeholders(catalog[lang][key])
			if len(want) != len(got) {
				t.Errorf("%s %q: placeholders %v, English has %v", lang, key, got, want)
				continue
			}
			for i := range want {
				if want[i] != got[i] {
					t.Errorf("%s %q: placeholders %v, English has %v", lang, key, got, want)
					break
				}
			}
		}
		for key := range catalog[lang] {
			if !Has("en", key) {
				t.Errorf("%s: %q is not in the English catalog", lang, key)
			}
		}
	}
}

func placeholders(s string) []string {
	m := placeholder.FindAllString(s, -1)
	seen := map[string]bool{}
	var out []string
	for _, p := range m {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

func TestRender(t *testing.T) {
	loc := time.FixedZone("CST", -6*3600)
	at := time.Date(2026, 12, 7, 15, 4, 0, 0, loc)
	o := Options{Lang: "en", Unit: temp.F, Loc: loc}
	got := T(o, "alert.high.title", Args{"unit": "Walk-in", "temp": Temp(temp.FtoC(45.4))})
	if got != "🔴 Walk-in is too warm: 45.4°F" {
		t.Fatal(got)
	}
	got = T(o, "check.failed.body", Args{"limit": Limit{C: temp.HotHoldMinC}, "action": "Reheated", "staff": "RM"})
	if got != "Needs ≥ 135°F. Action taken: Reheated. Logged by RM." {
		t.Fatal(got)
	}
	if got := o.Clock(at); got != "3:04 PM" {
		t.Fatal(got)
	}
	if got := (Options{Lang: "zh", Loc: loc}).Clock(at); got != "15:04" {
		t.Fatal(got)
	}
	if got := o.Duration(95 * time.Minute); got != "1 h 35 min" {
		t.Fatal(got)
	}
	if got := (Options{Lang: "zh"}).Duration(2 * time.Hour); got != "2小时" {
		t.Fatal(got)
	}
	if got := (Options{Lang: "es", Loc: loc}).Date(at); got != "lun 7 dic" {
		t.Fatal(got)
	}
	if got := (Options{Lang: "zh", Loc: loc}).LongDate(at); got != "2026年12月7日" {
		t.Fatal(got)
	}
	if got := T(Options{Lang: "xx"}, "test.title", nil); got != "Holdtemp test" {
		t.Fatal("fallback:", got)
	}
	if got := T(o, "no.such.key", nil); got != "no.such.key" {
		t.Fatal(got)
	}
	if got := (Options{Unit: temp.C}).Format(Temp(5)); got != "5°C" {
		t.Fatal(got)
	}
}
