// SPDX-License-Identifier: AGPL-3.0-or-later

package notify

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/config"
	"github.com/lobojoel2003/holdtemp/internal/i18n"
	"github.com/lobojoel2003/holdtemp/internal/temp"
)

type capture struct {
	mu   sync.Mutex
	reqs []*http.Request
	body []string
	code int
}

func (c *capture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	c.mu.Lock()
	c.reqs = append(c.reqs, r)
	c.body = append(c.body, string(b))
	code := c.code
	c.mu.Unlock()
	if code == 0 {
		code = 200
	}
	w.WriteHeader(code)
}

var msg = Message{
	Event: "critical",
	Title: "alert.high.title",
	Body:  "alert.high.body",
	Args: i18n.Args{
		"unit": "Walk-in", "temp": i18n.Temp(temp.FtoC(46)), "max": i18n.Temp(temp.ColdHoldMaxC),
		"start": time.Date(2026, 12, 7, 2, 10, 0, 0, time.UTC), "duration": 40 * time.Minute,
	},
	URL: "http://hub.local:8080/#/",
}

func TestNtfy(t *testing.T) {
	c := &capture{}
	srv := httptest.NewServer(c)
	defer srv.Close()
	n := &Ntfy{URL: srv.URL + "/sub/path/kitchen-topic", Token: "tk"}
	r := Render(msg, i18n.Options{Lang: "es", Unit: temp.F, Loc: time.UTC}, time.Now())
	if err := n.Send(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if c.reqs[0].URL.Path != "/sub/path/" || c.reqs[0].Header.Get("Authorization") != "Bearer tk" {
		t.Fatalf("path %q auth %q", c.reqs[0].URL.Path, c.reqs[0].Header.Get("Authorization"))
	}
	var p map[string]any
	if err := json.Unmarshal([]byte(c.body[0]), &p); err != nil {
		t.Fatal(err)
	}
	if p["topic"] != "kitchen-topic" || p["priority"].(float64) != 5 || p["click"] != msg.URL {
		t.Fatalf("payload %v", p)
	}
	if p["title"] != "🔴 Walk-in está muy caliente: 46°F" {
		t.Fatalf("title %q", p["title"])
	}
	if !strings.Contains(p["message"].(string), "41°F") || !strings.Contains(p["message"].(string), "40 min") {
		t.Fatalf("message %q", p["message"])
	}
	if err := (&Ntfy{URL: srv.URL + "/"}).Send(context.Background(), r); err == nil {
		t.Fatal("want error for missing topic")
	}
}

func TestTwilio(t *testing.T) {
	c := &capture{}
	srv := httptest.NewServer(c)
	defer srv.Close()
	tw := &Twilio{AccountSID: "AC1", AuthToken: "secret", From: "+1500", To: []string{"+15551112222", "+15553334444"}, APIBase: srv.URL}
	r := Render(msg, i18n.Options{Lang: "en", Unit: temp.F, Loc: time.UTC}, time.Now())
	if err := tw.Send(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if len(c.reqs) != 2 || c.reqs[0].URL.Path != "/2010-04-01/Accounts/AC1/Messages.json" {
		t.Fatalf("reqs %d path %q", len(c.reqs), c.reqs[0].URL.Path)
	}
	user, pass, _ := c.reqs[0].BasicAuth()
	if user != "AC1" || pass != "secret" {
		t.Fatal("basic auth")
	}
	form, _ := url.ParseQuery(c.body[1])
	if form.Get("To") != "+15553334444" || !strings.HasPrefix(form.Get("Body"), "🔴 Walk-in is too warm: 46°F\nAbove 41°F since 2:10 AM (40 min)") || !strings.HasSuffix(form.Get("Body"), msg.URL) {
		t.Fatalf("form %v", form)
	}
	c.code = 400
	if err := tw.Send(context.Background(), r); err == nil || !strings.Contains(err.Error(), "••••") {
		t.Fatalf("err = %v", err)
	}
}

func TestWebhook(t *testing.T) {
	c := &capture{}
	srv := httptest.NewServer(c)
	defer srv.Close()
	w := &Webhook{URL: srv.URL, Headers: map[string]string{"X-Key": "k"}}
	r := Render(msg, i18n.Options{Lang: "zh", Unit: temp.C, Loc: time.UTC}, time.Now())
	if err := w.Send(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	var p map[string]string
	json.Unmarshal([]byte(c.body[0]), &p)
	if c.reqs[0].Header.Get("X-Key") != "k" || p["event"] != "critical" || !strings.Contains(p["title"], "7.8°C") {
		t.Fatalf("payload %v", p)
	}
}

type fakeSender struct {
	mu    sync.Mutex
	got   []Rendered
	fails int
}

func (f *fakeSender) Send(_ context.Context, r Rendered) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fails > 0 {
		f.fails--
		return errors.New("boom")
	}
	f.got = append(f.got, r)
	return nil
}

func (f *fakeSender) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.got)
}

func TestDispatcherRoutingAndRetry(t *testing.T) {
	d, err := New(nil, time.UTC, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	d.retries = []time.Duration{time.Millisecond, time.Millisecond}
	owner := &fakeSender{fails: 1}
	kitchen := &fakeSender{}
	d.Add(ChannelInfo{Name: "owner", Events: []string{"critical"}}, owner, i18n.Options{Lang: "en"})
	d.Add(ChannelInfo{Name: "kitchen", Events: []string{"nudge"}}, kitchen, i18n.Options{Lang: "es"})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { d.Run(ctx); close(done) }()
	d.Notify(msg)
	d.Notify(Message{Event: "nudge", Title: "cooling.nudge.title", Args: i18n.Args{"item": "chili"}})
	deadline := time.Now().Add(2 * time.Second)
	for (owner.count() < 1 || kitchen.count() < 1) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
	if owner.count() != 1 || kitchen.count() != 1 {
		t.Fatalf("owner %d kitchen %d", owner.count(), kitchen.count())
	}
	if kitchen.got[0].Title != "🌡 Hora de medir: chili" {
		t.Fatalf("title %q", kitchen.got[0].Title)
	}
	if err := d.Test(context.Background(), "nope", msg); err == nil {
		t.Fatal("want error for unknown channel")
	}
	if err := d.Test(context.Background(), "kitchen", msg); err != nil {
		t.Fatal(err)
	}
	if len(d.Channels()) != 2 {
		t.Fatal("channels")
	}
	all := RenderAll(msg, time.UTC, time.Now())
	if len(all) != 6 || !strings.Contains(all["zh-C"].Title, "温度过高") {
		t.Fatalf("render all: %v", all["zh-C"])
	}
}

func TestNewFromConfig(t *testing.T) {
	cfg := []config.Channel{
		{Type: "ntfy", Name: "a", URL: "https://ntfy.sh/x", Events: []string{"critical"}, Language: "en", TempUnit: "F"},
		{Type: "twilio", Name: "b", AccountSID: "a", AuthToken: "b", From: "c", To: []string{"d"}, Events: []string{"critical"}, Language: "es", TempUnit: "C"},
		{Type: "webhook", Name: "c", URL: "https://example.com", Events: []string{"info"}, Language: "zh", TempUnit: "C"},
	}
	d, err := New(cfg, time.UTC, nil, slog.Default())
	if err != nil || len(d.Channels()) != 3 {
		t.Fatalf("%v %v", d, err)
	}
	if _, err := New([]config.Channel{{Type: "pager"}}, time.UTC, nil, slog.Default()); err == nil {
		t.Fatal("want error")
	}
}
