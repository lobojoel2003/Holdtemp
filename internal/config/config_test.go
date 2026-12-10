// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDefaultValid(t *testing.T) {
	c, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if c.Kitchen.Unit() != "F" || c.Database.Driver != "sqlite" || !c.BLE.Enabled {
		t.Fatalf("%+v", c)
	}
}

func TestExampleLoads(t *testing.T) {
	t.Setenv("TWILIO_ACCOUNT_SID", "AC123")
	t.Setenv("TWILIO_AUTH_TOKEN", "tok")
	p := filepath.Join(t.TempDir(), "h.yaml")
	if err := os.WriteFile(p, []byte(Example), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Units) != 4 || len(c.Notify) != 2 || c.Notify[1].AccountSID != "AC123" {
		t.Fatalf("units %d notify %+v", len(c.Units), c.Notify)
	}
	if c.Kitchen.Location().String() != "America/Chicago" {
		t.Fatal(c.Kitchen.Location())
	}
}

func TestValidationErrors(t *testing.T) {
	p := filepath.Join(t.TempDir(), "h.yaml")
	os.WriteFile(p, []byte(`
kitchen: {temp_unit: K, language: fr, hours: "late"}
database: {driver: mysql}
notify:
  - {type: ntfy, url: "not a url", events: [panic]}
  - {type: twilio}
units:
  - {slug: a, name: A, kind: fridge, max: "41"}
  - {slug: a, name: B}
`), 0o600)
	_, err := Load(p)
	if err == nil {
		t.Fatal("want errors")
	}
	for _, want := range []string{"temp_unit", "kitchen.language", "kitchen.hours", "database.driver", "url", "unknown event", "twilio", "kind", "needs a unit", "duplicate slug"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %v", want, err)
		}
	}
	os.WriteFile(p, []byte("kitchen: {nmae: x}\n"), 0o600)
	if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "nmae") {
		t.Fatalf("unknown field: %v", err)
	}
	os.WriteFile(p, nil, 0o600)
	if _, err := Load(p); err != nil {
		t.Fatalf("empty file: %v", err)
	}
}

func TestHours(t *testing.T) {
	loc := time.UTC
	k := Kitchen{Hours: "06:00-23:00"}
	k.loc = loc
	at := func(h, m int) time.Time { return time.Date(2026, 12, 7, h, m, 0, 0, loc) }
	if k.OpenAt(at(5, 59)) || !k.OpenAt(at(6, 0)) || k.OpenAt(at(23, 0)) {
		t.Fatal("day hours")
	}
	if o, ok := k.OpenedAt(at(10, 0)); !ok || !o.Equal(at(6, 0)) {
		t.Fatal(o, ok)
	}
	k.Hours = "16:00-02:00"
	if !k.OpenAt(at(1, 0)) || k.OpenAt(at(3, 0)) || !k.OpenAt(at(17, 0)) {
		t.Fatal("overnight hours")
	}
	if o, ok := k.OpenedAt(at(1, 0)); !ok || !o.Equal(time.Date(2026, 12, 6, 16, 0, 0, 0, loc)) {
		t.Fatal(o, ok)
	}
	k.Hours = ""
	if !k.OpenAt(at(3, 0)) {
		t.Fatal("always open")
	}
}

func TestPackagedConfigLoads(t *testing.T) {
	c, err := Load("../../deploy/packaging/holdtemp.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if c.Database.DSN != "/var/lib/holdtemp/holdtemp.db" || len(c.Notify) != 0 || len(c.Units) != 0 {
		t.Fatalf("%+v", c)
	}
}
