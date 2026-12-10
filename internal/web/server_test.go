// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/config"
	"github.com/lobojoel2003/holdtemp/internal/hub"
	"github.com/lobojoel2003/holdtemp/internal/model"
	"github.com/lobojoel2003/holdtemp/internal/store"
	"github.com/lobojoel2003/holdtemp/internal/temp"
)

type env struct {
	t   *testing.T
	srv *httptest.Server
	hub *hub.Hub
	c   *http.Client
}

func newEnv(t *testing.T, mutate func(*config.Config)) *env {
	t.Helper()
	cfg := config.Default()
	cfg.Kitchen.Timezone = "UTC"
	cfg.Alerts.DailySummary = ""
	cfg.Units = []config.Unit{
		{Slug: "walk-in", Name: "Walk-in", Kind: "cooler", Sensor: "AA:BB:CC:DD:EE:FF"},
		{Slug: "steam", Name: "Steam table", Kind: "hot_holding", CheckEvery: 2 * time.Hour},
	}
	if mutate != nil {
		mutate(cfg)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	st, err := store.Open(ctx, "sqlite", filepath.Join(t.TempDir(), "w.db"))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h, err := hub.New(ctx, hub.Options{Config: cfg, Store: st, Logger: log})
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(ctx, h, log)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(func() { srv.Close(); st.Close() })
	jar, _ := cookiejar.New(nil)
	return &env{t: t, srv: srv, hub: h, c: &http.Client{Jar: jar, Timeout: 10 * time.Second}}
}

func (e *env) do(method, path, body string, out any) int {
	e.t.Helper()
	req, _ := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := e.c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		b, _ := io.ReadAll(resp.Body)
		if err := json.Unmarshal(b, out); err != nil {
			e.t.Fatalf("%s %s: %v: %s", method, path, err, b)
		}
	}
	return resp.StatusCode
}

func TestOpenKitchenFlow(t *testing.T) {
	e := newEnv(t, nil)
	var status map[string]any
	if code := e.do("GET", "/api/v1/status", "", &status); code != 200 || status["role"] != "admin" {
		t.Fatalf("status %d %v", code, status)
	}
	// A reading arrives over HTTP.
	var acc map[string]int
	if code := e.do("POST", "/api/v1/ingest", `{"id":"aa-bb-cc-dd-ee-ff","temp_f":38.2}`, &acc); code != 202 || acc["accepted"] != 1 {
		t.Fatalf("ingest %d %v", code, acc)
	}
	var units []hub.UnitView
	e.do("GET", "/api/v1/units", "", &units)
	if len(units) != 2 || units[0].TempC == nil || units[0].State != hub.StateOK {
		t.Fatalf("units %+v", units)
	}
	var series map[string]any
	if code := e.do("GET", "/api/v1/units/1/series?hours=6", "", &series); code != 200 || len(series["points"].([]any)) != 1 {
		t.Fatalf("series %d %v", code, series)
	}
	// A hot-holding check that fails.
	var check map[string]any
	body := `{"unit_id":2,"temp_c":` + ftoa(temp.FtoC(128)) + `,"staff":"Ana","action":"reheat"}`
	if code := e.do("POST", "/api/v1/checks", body, &check); code != 201 || check["ok"] != false {
		t.Fatalf("check %d %v", code, check)
	}
	var checks []map[string]any
	e.do("GET", "/api/v1/checks", "", &checks)
	if len(checks) != 1 {
		t.Fatalf("checks %v", checks)
	}
	// Cooling wizard.
	var batch map[string]any
	if code := e.do("POST", "/api/v1/cooling", `{"item":"Chili","temp_c":60,"staff":"JL"}`, &batch); code != 201 || len(batch["stages"].([]any)) != 2 {
		t.Fatalf("cooling %d %v", code, batch)
	}
	if code := e.do("POST", "/api/v1/cooling/1/temps", `{"temp_c":20,"staff":"JL"}`, &batch); code != 200 || batch["stage1_at"] == nil {
		t.Fatalf("temp %d %v", code, batch)
	}
	var cooling map[string][]any
	e.do("GET", "/api/v1/cooling", "", &cooling)
	if len(cooling["active"]) != 1 {
		t.Fatalf("cooling %v", cooling)
	}
	var detail map[string]any
	if code := e.do("GET", "/api/v1/cooling/1", "", &detail); code != 200 || len(detail["points"].([]any)) != 2 {
		t.Fatalf("detail %d %v", code, detail)
	}
	if code := e.do("POST", "/api/v1/cooling/1/resolve", `{"action":"reheat_restart","staff":"JL"}`, nil); code != 400 {
		t.Fatalf("reheat on active batch: %d", code)
	}
	// Validation and unknown routes.
	var errBody map[string]string
	if code := e.do("POST", "/api/v1/units", `{"name":"","kind":"cooler"}`, &errBody); code != 400 || errBody["error"] == "" {
		t.Fatalf("validation %d %v", code, errBody)
	}
	if code := e.do("POST", "/api/v1/units", `{"name":"x","kind":"cooler","bogus":1}`, nil); code != 400 {
		t.Fatalf("unknown field %d", code)
	}
	if code := e.do("GET", "/api/v1/nope", "", nil); code != 404 {
		t.Fatalf("unknown route %d", code)
	}
	if code := e.do("GET", "/api/v1/cooling/99", "", nil); code != 404 {
		t.Fatalf("missing batch %d", code)
	}
	// Units CRUD.
	var u map[string]any
	if code := e.do("POST", "/api/v1/units", `{"name":"Reach-in","kind":"cooler","max_c":5}`, &u); code != 201 || u["slug"] != "reach-in" {
		t.Fatalf("create %d %v", code, u)
	}
	if code := e.do("PUT", "/api/v1/units/3", `{"name":"Reach-in 1","kind":"cooler","max_c":4,"alert_delay_s":900}`, &u); code != 200 || u["name"] != "Reach-in 1" {
		t.Fatalf("update %d %v", code, u)
	}
	if code := e.do("DELETE", "/api/v1/units/3", "", nil); code != 204 {
		t.Fatalf("archive %d", code)
	}
	var sensors []map[string]any
	e.do("GET", "/api/v1/sensors", "", &sensors)
	if len(sensors) != 1 || sensors[0]["unit_name"] != "Walk-in" {
		t.Fatalf("sensors %v", sensors)
	}
	if code := e.do("PUT", "/api/v1/sensors/AA:BB:CC:DD:EE:FF", `{"label":"Walk-in tag","offset_c":-0.3}`, nil); code != 200 {
		t.Fatalf("sensor update %d", code)
	}
	var settings map[string]any
	if code := e.do("PUT", "/api/v1/settings", `{"name":"Rosa's","temp_unit":"F","language":"es","hours":"06:00-22:00","staff":["RM","Ana"]}`, &settings); code != 200 {
		t.Fatalf("settings %d %v", code, settings)
	}
	var alerts []any
	if code := e.do("GET", "/api/v1/alerts?days=2", "", &alerts); code != 200 {
		t.Fatalf("alerts %d", code)
	}
	if code := e.do("GET", "/api/v1/alerts?days=0", "", nil); code != 400 {
		t.Fatalf("bad days %d", code)
	}
	if code := e.do("POST", "/api/v1/notify/test", `{}`, nil); code != 400 {
		t.Fatalf("test notify without channels %d", code)
	}
}

func ftoa(f float64) string { b, _ := json.Marshal(f); return string(b) }

func TestReportExportAndStatic(t *testing.T) {
	e := newEnv(t, nil)
	e.hub.Ingest(context.Background(), modelReading("AA:BB:CC:DD:EE:FF", 3))
	resp, err := e.c.Get(e.srv.URL + "/report?lang=es&unit=C")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(b), "Registro de temperaturas") || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "unsafe-inline") {
		t.Fatalf("report %d", resp.StatusCode)
	}
	resp, err = e.c.Get(e.srv.URL + "/api/v1/export/readings.csv?days=2")
	if err != nil {
		t.Fatal(err)
	}
	b, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.HasPrefix(string(b), "unit,sensor,time,temp_c") || !strings.Contains(resp.Header.Get("Content-Disposition"), "holdtemp-readings-") {
		t.Fatalf("export %d %s", resp.StatusCode, b)
	}
	if code := e.do("GET", "/api/v1/export/secrets.csv", "", nil); code != 404 {
		t.Fatalf("unknown export %d", code)
	}
	if code := e.do("GET", "/report?from=2026-13-01", "", nil); code != 400 {
		t.Fatalf("bad date %d", code)
	}
	resp, err = e.c.Get(e.srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("static %d %v", resp.StatusCode, resp.Header)
	}
	resp, _ = e.c.Get(e.srv.URL + "/healthz")
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("healthz %d", resp.StatusCode)
	}
}

func TestPINs(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.Auth.StaffPIN, c.Auth.AdminPIN = "1234", "9876"
		c.Auth.IngestTokens = []string{"tok"}
	})
	var st map[string]any
	e.do("GET", "/api/v1/status", "", &st)
	if st["role"] != "none" || st["kitchen"] != nil {
		t.Fatalf("anonymous status leaks kitchen: %v", st)
	}
	if code := e.do("GET", "/api/v1/units", "", nil); code != 401 {
		t.Fatalf("units without PIN: %d", code)
	}
	if code := e.do("GET", "/report", "", nil); code != 401 {
		t.Fatalf("report without PIN: %d", code)
	}
	if code := e.do("POST", "/api/v1/login", `{"pin":"0000"}`, nil); code != 401 {
		t.Fatalf("wrong PIN: %d", code)
	}
	if code := e.do("POST", "/api/v1/login", `{"pin":"1234"}`, nil); code != 200 {
		t.Fatalf("staff PIN: %d", code)
	}
	if code := e.do("GET", "/api/v1/units", "", nil); code != 200 {
		t.Fatalf("units with staff session: %d", code)
	}
	if code := e.do("POST", "/api/v1/units", `{"name":"x","kind":"cooler"}`, nil); code != 403 {
		t.Fatalf("staff creating unit: %d", code)
	}
	if code := e.do("POST", "/api/v1/login", `{"pin":"9876"}`, nil); code != 200 {
		t.Fatalf("admin PIN: %d", code)
	}
	if code := e.do("POST", "/api/v1/units", `{"name":"x","kind":"cooler"}`, nil); code != 201 {
		t.Fatalf("admin creating unit: %d", code)
	}
	// Ingest needs the token.
	if code := e.do("POST", "/api/v1/ingest", `{"id":"a","temp_c":1}`, nil); code != 401 {
		t.Fatalf("ingest without token: %d", code)
	}
	if code := e.do("POST", "/api/v1/ingest?token=tok", `{"id":"a","temp_c":1}`, nil); code != 202 {
		t.Fatalf("ingest with token: %d", code)
	}
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/v1/ingest/ruuvi-gateway", strings.NewReader(`{"data":{"tags":{"CB:B8:33:4C:88:4F":{"rssi":-60,"data":"0201061BFF99040512FC5394C37C0004FFFC040CAC364200CDCBB8334C884F"}}}}`))
	req.Header.Set("Authorization", "Bearer tok")
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 202 {
		t.Fatalf("gateway ingest %v %v", resp, err)
	}
	resp.Body.Close()
	// Forms from other sites cannot post.
	req, _ = http.NewRequest("POST", e.srv.URL+"/api/v1/checks", strings.NewReader("unit_id=1&temp_c=1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, _ = e.c.Do(req)
	resp.Body.Close()
	if resp.StatusCode != 415 {
		t.Fatalf("form post %d", resp.StatusCode)
	}
	// Logout drops the session; lockout after five wrong PINs.
	e.do("POST", "/api/v1/logout", `{}`, nil)
	if code := e.do("GET", "/api/v1/units", "", nil); code != 401 {
		t.Fatalf("after logout: %d", code)
	}
	for i := 0; i < 5; i++ {
		e.do("POST", "/api/v1/login", `{"pin":"1111"}`, nil)
	}
	if code := e.do("POST", "/api/v1/login", `{"pin":"1234"}`, nil); code != 429 {
		t.Fatalf("lockout: %d", code)
	}
}

func TestSessionTampering(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Auth.StaffPIN = "1234" })
	cfg := *e.hub.Config()
	s := &Server{cfg: &cfg, secret: []byte("k")}
	staff := s.sign(RoleStaff, time.Now().Add(time.Hour))
	if r, ok := s.verify(staff); !ok || r != RoleStaff {
		t.Fatalf("verify %d %v", r, ok)
	}
	if _, ok := s.verify(s.sign(RoleAdmin, time.Now().Add(time.Hour))); ok {
		t.Fatal("admin cookie accepted with no admin PIN configured")
	}
	if _, ok := s.verify(strings.Replace(staff, "1.", "2.", 1)); ok {
		t.Fatal("tampered cookie accepted")
	}
	if _, ok := s.verify(s.sign(RoleStaff, time.Now().Add(-time.Minute))); ok {
		t.Fatal("expired cookie accepted")
	}
	// Changing the PIN signs everyone out.
	cfg.Auth.StaffPIN = "5678"
	if _, ok := s.verify(staff); ok {
		t.Fatal("session survived a PIN change")
	}
}

func TestEventsStream(t *testing.T) {
	e := newEnv(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", e.srv.URL+"/api/v1/events", nil)
	resp, err := e.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatal(resp.Header)
	}
	rd := bufio.NewReader(resp.Body)
	rd.ReadString('\n') // "retry: 3000"
	line, _ := rd.ReadString('\n')
	if !strings.HasPrefix(line, "event: hello") {
		t.Fatalf("first event %q", line)
	}
	for e.hub.Bus().Subscribers() == 0 {
		time.Sleep(5 * time.Millisecond)
	}
	go e.hub.Ingest(context.Background(), modelReading("AA:BB:CC:DD:EE:FF", 4))
	for {
		line, err = rd.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(line, "event: reading") {
			return
		}
	}
}

func modelReading(id string, c float64) model.Reading {
	return model.Reading{SensorID: id, Source: "test", TempC: c}
}
