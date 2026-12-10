// SPDX-License-Identifier: AGPL-3.0-or-later

// Package config loads holdtemp.yaml.
package config

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/lobojoel2003/holdtemp/drivers"
	"github.com/lobojoel2003/holdtemp/internal/mqtt"

	"github.com/lobojoel2003/holdtemp/internal/temp"
)

// Example is the annotated example configuration, also printed by
// `holdtemp config`.
//
//go:embed holdtemp.example.yaml
var Example string

// Config is the whole hub configuration.
type Config struct {
	Kitchen  Kitchen   `yaml:"kitchen"`
	HTTP     HTTP      `yaml:"http"`
	Auth     Auth      `yaml:"auth"`
	Database Database  `yaml:"database"`
	Sensors  Sensors   `yaml:"sensors"`
	BLE      BLE       `yaml:"ble"`
	MQTT     MQTT      `yaml:"mqtt"`
	Alerts   Alerts    `yaml:"alerts"`
	Cooling  Cooling   `yaml:"cooling"`
	Report   Report    `yaml:"report"`
	Notify   []Channel `yaml:"notify"`
	Units    []Unit    `yaml:"units"`

	// Path is the file the configuration was read from, if any.
	Path string `yaml:"-"`
}

// Kitchen describes the site.
type Kitchen struct {
	Name     string   `yaml:"name"`
	Timezone string   `yaml:"timezone"`  // IANA name; empty = system zone
	TempUnit string   `yaml:"temp_unit"` // F or C
	Language string   `yaml:"language"`  // en, es or zh: default for reports
	Hours    string   `yaml:"hours"`     // "06:00-23:00": check reminders only inside
	Staff    []string `yaml:"staff"`     // names or initials offered in the app

	loc *time.Location
}

// Location returns the kitchen's time zone.
func (k Kitchen) Location() *time.Location {
	if k.loc != nil {
		return k.loc
	}
	return time.Local
}

// Unit returns the configured display unit.
func (k Kitchen) Unit() temp.Unit {
	if u, err := temp.ParseUnit(k.TempUnit); err == nil {
		return u
	}
	return temp.F
}

// HTTP configures the web server.
type HTTP struct {
	Listen  string `yaml:"listen"`
	BaseURL string `yaml:"base_url"` // used for links in notifications
}

// Auth configures access to the dashboard and ingest API.
type Auth struct {
	StaffPIN      string   `yaml:"staff_pin"`      // log checks and cooling
	AdminPIN      string   `yaml:"admin_pin"`      // edit units, sensors, settings
	IngestTokens  []string `yaml:"ingest_tokens"`  // bearer tokens for POST /api/v1/ingest*
	SessionSecret string   `yaml:"session_secret"` // generated and stored if empty
}

// Database selects SQLite (default) or PostgreSQL.
type Database struct {
	Driver string `yaml:"driver"` // sqlite or postgres
	DSN    string `yaml:"dsn"`    // file path for sqlite, URL for postgres
}

// Sensors tunes ingestion.
type Sensors struct {
	StoreEvery    time.Duration `yaml:"store_every"`
	OfflineAfter  time.Duration `yaml:"offline_after"`
	RetentionDays int           `yaml:"retention_days"`
	LowBatteryMV  int           `yaml:"low_battery_mv"`
	LowBatteryPct int           `yaml:"low_battery_pct"`
}

// BLE configures the built-in Bluetooth scanner (Linux/BlueZ only).
type BLE struct {
	Enabled bool     `yaml:"enabled"`
	Adapter string   `yaml:"adapter"`
	Allow   []string `yaml:"allow"` // if set, only these MAC addresses are kept
}

// MQTT configures the broker connection used to receive readings from
// remote collectors and gateways and to publish unit state and alerts.
type MQTT struct {
	Enabled      bool           `yaml:"enabled"`
	Broker       string         `yaml:"broker"`
	ClientID     string         `yaml:"client_id"`
	Username     string         `yaml:"username"`
	Password     string         `yaml:"password"`
	TopicPrefix  string         `yaml:"topic_prefix"`
	PublishState bool           `yaml:"publish_state"`
	Subscribe    []Subscription `yaml:"subscribe"`
}

// Subscription is one MQTT topic filter and the payload format on it.
type Subscription struct {
	Topic  string `yaml:"topic"`
	Format string `yaml:"format"` // holdtemp, theengs, ruuvi-gateway, value
	Unit   string `yaml:"unit"`   // for format "value": C (default) or F
}

// Alerts tunes alarm notifications.
type Alerts struct {
	Repeat       time.Duration `yaml:"repeat"`        // re-send an unacknowledged alarm
	RecoverAfter time.Duration `yaml:"recover_after"` // back in range this long clears it
	DailySummary string        `yaml:"daily_summary"` // "06:30": morning summary, empty = off
}

// Cooling tunes the cooling wizard reminders.
type Cooling struct {
	NudgeEvery time.Duration `yaml:"nudge_every"` // remind to log a temperature
	WarnBefore time.Duration `yaml:"warn_before"` // warn ahead of a stage deadline
}

// Report configures the inspection report.
type Report struct {
	CheckTimes []string `yaml:"check_times"` // sensor readings shown as log entries
	Template   string   `yaml:"template"`    // custom html/template file
	Footer     string   `yaml:"footer"`
}

// Channel is one notification destination.
type Channel struct {
	Type     string   `yaml:"type"` // ntfy, twilio, webhook
	Name     string   `yaml:"name"`
	Events   []string `yaml:"events"`   // critical, warning, recovered, info, nudge, summary
	Language string   `yaml:"language"` // en, es, zh
	TempUnit string   `yaml:"temp_unit"`

	// ntfy and webhook
	URL     string            `yaml:"url"`
	Token   string            `yaml:"token"`
	Headers map[string]string `yaml:"headers"`

	// twilio
	AccountSID string   `yaml:"account_sid"`
	AuthToken  string   `yaml:"auth_token"`
	From       string   `yaml:"from"`
	To         []string `yaml:"to"`
}

// Unit seeds a refrigeration or holding unit on startup. Units are matched
// by slug; edits made in the app are kept unless the config changes.
type Unit struct {
	Slug       string        `yaml:"slug"`
	Name       string        `yaml:"name"`
	Kind       string        `yaml:"kind"` // cooler, freezer, hot_holding, ambient, other
	Sensor     string        `yaml:"sensor"`
	Min        string        `yaml:"min"` // "135F"
	Max        string        `yaml:"max"` // "41F"
	AlertDelay time.Duration `yaml:"alert_delay"`
	CheckEvery time.Duration `yaml:"check_every"`
}

// Default returns the configuration used when no file is given.
func Default() *Config {
	return &Config{
		Kitchen:  Kitchen{Name: "My kitchen", TempUnit: "F", Language: "en", Hours: "06:00-23:00"},
		HTTP:     HTTP{Listen: ":8080"},
		Database: Database{Driver: "sqlite", DSN: "holdtemp.db"},
		Sensors: Sensors{
			StoreEvery:    time.Minute,
			OfflineAfter:  15 * time.Minute,
			RetentionDays: 730,
			LowBatteryMV:  2500,
			LowBatteryPct: 15,
		},
		BLE:     BLE{Enabled: true, Adapter: "hci0"},
		MQTT:    MQTT{Broker: "tcp://localhost:1883", ClientID: "holdtemp", TopicPrefix: "holdtemp", PublishState: true},
		Alerts:  Alerts{Repeat: time.Hour, RecoverAfter: 5 * time.Minute, DailySummary: "06:30"},
		Cooling: Cooling{NudgeEvery: 30 * time.Minute, WarnBefore: 30 * time.Minute},
		Report:  Report{CheckTimes: []string{"08:00", "14:00", "20:00"}},
	}
}

var envRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// Load reads a YAML file on top of the defaults. ${VAR} references are
// replaced with environment variables, so secrets can stay out of the file.
func Load(path string) (*Config, error) {
	c := Default()
	if path == "" {
		return c, c.Validate()
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	expanded := envRef.ReplaceAllStringFunc(string(b), func(m string) string {
		return os.Getenv(envRef.FindStringSubmatch(m)[1])
	})
	dec := yaml.NewDecoder(strings.NewReader(expanded))
	dec.KnownFields(true)
	if err := dec.Decode(c); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	c.Path = path
	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// Events notification channels can subscribe to.
var Events = []string{"critical", "warning", "recovered", "info", "nudge", "summary"}

// DefaultEvents is used for a channel that lists none.
var DefaultEvents = []string{"critical", "warning", "recovered", "summary"}

// Languages the hub can write notifications and reports in.
var Languages = []string{"en", "es", "zh"}

// UnitKinds are the unit kinds the hub knows limits for.
var UnitKinds = []string{"cooler", "freezer", "hot_holding", "ambient", "other"}

// Validate checks the configuration and fills derived values.
func (c *Config) Validate() error {
	var errs []error
	add := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }

	if c.Kitchen.Timezone != "" {
		loc, err := time.LoadLocation(c.Kitchen.Timezone)
		if err != nil {
			add("kitchen.timezone: %v", err)
		}
		c.Kitchen.loc = loc
	}
	if _, err := temp.ParseUnit(c.Kitchen.TempUnit); err != nil {
		add("kitchen.temp_unit: %v", err)
	}
	if !contains(Languages, c.Kitchen.Language) {
		add("kitchen.language: %q is not one of %v", c.Kitchen.Language, Languages)
	}
	if c.Kitchen.Hours != "" {
		if _, _, err := ParseHours(c.Kitchen.Hours); err != nil {
			add("kitchen.hours: %v", err)
		}
	}
	switch c.Database.Driver {
	case "sqlite", "postgres":
	default:
		add("database.driver: %q (want sqlite or postgres)", c.Database.Driver)
	}
	if c.Database.DSN == "" {
		add("database.dsn is empty")
	}
	if c.Sensors.StoreEvery < time.Second {
		add("sensors.store_every must be at least 1s")
	}
	if c.Sensors.OfflineAfter < time.Minute {
		add("sensors.offline_after must be at least 1m")
	}
	if c.Alerts.RecoverAfter < 0 || c.Alerts.Repeat < 0 {
		add("alerts: durations must not be negative")
	}
	if c.Alerts.DailySummary != "" {
		if _, err := ParseClock(c.Alerts.DailySummary); err != nil {
			add("alerts.daily_summary: %v", err)
		}
	}
	if c.Cooling.NudgeEvery < 0 || c.Cooling.WarnBefore < 0 {
		add("cooling: durations must not be negative")
	}
	for _, t := range c.Report.CheckTimes {
		if _, err := ParseClock(t); err != nil {
			add("report.check_times: %v", err)
		}
	}
	if c.MQTT.Enabled {
		if err := mqtt.ValidateBroker(c.MQTT.Broker); err != nil {
			add("mqtt.broker: %v", err)
		}
		for i, s := range c.MQTT.Subscribe {
			switch s.Format {
			case "holdtemp", "theengs", "ruuvi-gateway", "value":
			default:
				add("mqtt.subscribe[%d].format: %q (want holdtemp, theengs, ruuvi-gateway or value)", i, s.Format)
			}
			if err := mqtt.ValidateFilter(s.Topic); err != nil {
				add("mqtt.subscribe[%d].topic: %v", i, err)
			}
			if s.Unit != "" {
				if _, err := temp.ParseUnit(s.Unit); err != nil {
					add("mqtt.subscribe[%d].unit: %v", i, err)
				}
			}
		}
	}
	names := map[string]bool{}
	for i := range c.Notify {
		ch := &c.Notify[i]
		if ch.Name == "" {
			ch.Name = fmt.Sprintf("%s-%d", ch.Type, i+1)
		}
		if names[ch.Name] {
			add("notify[%d]: duplicate name %q", i, ch.Name)
		}
		names[ch.Name] = true
		if len(ch.Events) == 0 {
			ch.Events = append([]string(nil), DefaultEvents...)
		}
		for _, e := range ch.Events {
			if !contains(Events, e) {
				add("notify[%d].events: unknown event %q (want %v)", i, e, Events)
			}
		}
		if ch.Language == "" {
			ch.Language = c.Kitchen.Language
		}
		if !contains(Languages, ch.Language) {
			add("notify[%d].language: %q is not one of %v", i, ch.Language, Languages)
		}
		if ch.TempUnit == "" {
			ch.TempUnit = c.Kitchen.TempUnit
		}
		switch ch.Type {
		case "ntfy", "webhook":
			if u, err := url.Parse(ch.URL); err != nil || u.Scheme == "" || u.Host == "" {
				add("notify[%d] (%s): url %q is not an absolute URL", i, ch.Type, ch.URL)
			}
		case "twilio":
			if ch.AccountSID == "" || ch.AuthToken == "" || ch.From == "" || len(ch.To) == 0 {
				add("notify[%d] (twilio): account_sid, auth_token, from and to are required", i)
			}
		default:
			add("notify[%d]: unknown type %q (want ntfy, twilio or webhook)", i, ch.Type)
		}
	}
	slugs := map[string]bool{}
	sensors := map[string]string{}
	for i, u := range c.Units {
		if u.Sensor != "" {
			id := drivers.NormalizeMAC(u.Sensor)
			if other, ok := sensors[id]; ok {
				add("units[%d]: sensor %s is already used by unit %q", i, u.Sensor, other)
			}
			sensors[id] = u.Slug
		}
		if u.Slug == "" || u.Name == "" {
			add("units[%d]: slug and name are required", i)
		}
		if slugs[u.Slug] {
			add("units[%d]: duplicate slug %q", i, u.Slug)
		}
		slugs[u.Slug] = true
		if u.Kind != "" && !contains(UnitKinds, u.Kind) {
			add("units[%d].kind: %q is not one of %v", i, u.Kind, UnitKinds)
		}
		for _, v := range []string{u.Min, u.Max} {
			if v != "" {
				if _, err := temp.Parse(v); err != nil {
					add("units[%d]: %v", i, err)
				}
			}
		}
	}
	return errors.Join(errs...)
}

// ParseClock parses "HH:MM" into minutes after midnight.
func ParseClock(s string) (int, error) {
	t, err := time.Parse("15:04", strings.TrimSpace(s))
	if err != nil {
		return 0, fmt.Errorf("%q is not a HH:MM time", s)
	}
	return t.Hour()*60 + t.Minute(), nil
}

// ParseHours parses "06:00-23:00" into start and end minutes. The end may
// be earlier than the start for kitchens open past midnight.
func ParseHours(s string) (start, end int, err error) {
	a, b, ok := strings.Cut(s, "-")
	if !ok {
		return 0, 0, fmt.Errorf("%q: want HH:MM-HH:MM", s)
	}
	if start, err = ParseClock(a); err != nil {
		return
	}
	end, err = ParseClock(b)
	return
}

// OpenAt reports whether t falls within the kitchen's open hours. An empty
// hours string means always open.
func (k Kitchen) OpenAt(t time.Time) bool {
	if k.Hours == "" {
		return true
	}
	start, end, err := ParseHours(k.Hours)
	if err != nil || start == end {
		return true
	}
	lt := t.In(k.Location())
	m := lt.Hour()*60 + lt.Minute()
	if start < end {
		return m >= start && m < end
	}
	return m >= start || m < end
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// OpenedAt returns when the current open period began, if the kitchen is
// open at t. With no hours set the kitchen is always open and the zero time
// is returned.
func (k Kitchen) OpenedAt(t time.Time) (time.Time, bool) {
	if !k.OpenAt(t) {
		return time.Time{}, false
	}
	start, end, err := ParseHours(k.Hours)
	if k.Hours == "" || err != nil || start == end {
		return time.Time{}, true
	}
	lt := t.In(k.Location())
	day := time.Date(lt.Year(), lt.Month(), lt.Day(), 0, 0, 0, 0, k.Location())
	opened := day.Add(time.Duration(start) * time.Minute)
	if opened.After(lt) { // overnight hours, opened yesterday
		opened = day.AddDate(0, 0, -1).Add(time.Duration(start) * time.Minute)
	}
	return opened, true
}
