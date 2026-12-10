// SPDX-License-Identifier: AGPL-3.0-or-later

// Package i18n renders the hub's notifications and printed reports in
// English, Spanish and Simplified Chinese. (The app's own strings live in
// web/i18n.js.)
package i18n

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/temp"
)

// Languages lists the supported languages, in menu order.
var Languages = []string{"en", "es", "zh"}

// Names are the languages' own names.
var Names = map[string]string{"en": "English", "es": "Español", "zh": "中文"}

// Temp is a Celsius temperature argument, rendered in the reader's unit.
type Temp float64

// Limit is a limit argument: "≤ 41°F" or "≥ 135°F".
type Limit struct {
	C   float64
	Max bool // true for "at or below"
}

// Action is a corrective action: a known action key ("reheat") is
// translated, anything else is shown as typed.
type Action string

// Args are named message arguments.
type Args map[string]any

// Options control how arguments are rendered.
type Options struct {
	Lang string
	Unit temp.Unit
	Loc  *time.Location
}

// T renders message key in the options' language. Missing translations
// fall back to English; a missing key renders as the key itself.
func T(o Options, key string, args Args) string {
	msg, ok := catalog[o.Lang][key]
	if !ok {
		if msg, ok = catalog["en"][key]; !ok {
			return key
		}
	}
	if len(args) == 0 {
		return msg
	}
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, 2*len(args))
	for _, k := range keys {
		pairs = append(pairs, "{"+k+"}", o.Format(args[k]))
	}
	return strings.NewReplacer(pairs...).Replace(msg)
}

// Format renders one argument.
func (o Options) Format(v any) string {
	switch x := v.(type) {
	case Temp:
		if math.IsNaN(float64(x)) {
			return "—"
		}
		return temp.Format(float64(x), o.unit())
	case Limit:
		sym := "≥"
		if x.Max {
			sym = "≤"
		}
		return sym + " " + temp.Format(x.C, o.unit())
	case Action:
		if x == "" {
			return "—"
		}
		if Has(o.Lang, "action."+string(x)) || Has("en", "action."+string(x)) {
			return T(o, "action."+string(x), nil)
		}
		return string(x)
	case time.Time:
		return o.Clock(x)
	case time.Duration:
		return o.Duration(x)
	case string:
		return x
	case fmt.Stringer:
		return x.String()
	}
	return fmt.Sprint(v)
}

func (o Options) unit() temp.Unit {
	if o.Unit == "" {
		return temp.F
	}
	return o.Unit
}

func (o Options) loc() *time.Location {
	if o.Loc == nil {
		return time.Local
	}
	return o.Loc
}

// Clock renders a time of day: "3:04 PM" in English, "15:04" otherwise.
func (o Options) Clock(t time.Time) string {
	t = t.In(o.loc())
	if o.Lang == "en" || o.Lang == "" {
		return t.Format("3:04 PM")
	}
	return t.Format("15:04")
}

// Date renders a short date: "Mon Dec 7", "lun 7 dic", "12月7日 周一".
func (o Options) Date(t time.Time) string {
	t = t.In(o.loc())
	switch o.Lang {
	case "es":
		return fmt.Sprintf("%s %d %s", esDays[t.Weekday()], t.Day(), esMonths[t.Month()-1])
	case "zh":
		return fmt.Sprintf("%d月%d日 %s", t.Month(), t.Day(), zhDays[t.Weekday()])
	}
	return t.Format("Mon Jan 2")
}

// LongDate renders a full date: "December 7, 2026", "7 de diciembre de 2026", "2026年12月7日".
func (o Options) LongDate(t time.Time) string {
	t = t.In(o.loc())
	switch o.Lang {
	case "es":
		return fmt.Sprintf("%d de %s de %d", t.Day(), esMonthsLong[t.Month()-1], t.Year())
	case "zh":
		return fmt.Sprintf("%d年%d月%d日", t.Year(), t.Month(), t.Day())
	}
	return t.Format("January 2, 2006")
}

// DateTime renders a date and time.
func (o Options) DateTime(t time.Time) string { return o.Date(t) + " " + o.Clock(t) }

// Duration renders "2 h 5 min", "45 min" or "2小时5分钟".
func (o Options) Duration(d time.Duration) string {
	if d < 0 {
		d = -d
	}
	m := int((d + 30*time.Second) / time.Minute)
	h, m := m/60, m%60
	if o.Lang == "zh" {
		switch {
		case h == 0:
			return fmt.Sprintf("%d分钟", m)
		case m == 0:
			return fmt.Sprintf("%d小时", h)
		}
		return fmt.Sprintf("%d小时%d分钟", h, m)
	}
	switch {
	case h == 0:
		return fmt.Sprintf("%d min", m)
	case m == 0:
		return fmt.Sprintf("%d h", h)
	}
	return fmt.Sprintf("%d h %d min", h, m)
}

var (
	esDays       = [...]string{"dom", "lun", "mar", "mié", "jue", "vie", "sáb"}
	esMonths     = [...]string{"ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sep", "oct", "nov", "dic"}
	esMonthsLong = [...]string{"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"}
	zhDays       = [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
)

// Keys returns every key of the English catalog (used by tests).
func Keys() []string {
	out := make([]string, 0, len(catalog["en"]))
	for k := range catalog["en"] {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Has reports whether lang has its own translation of key.
func Has(lang, key string) bool {
	_, ok := catalog[lang][key]
	return ok
}
