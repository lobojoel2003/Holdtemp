// SPDX-License-Identifier: AGPL-3.0-or-later

// Package notify delivers alerts and reminders to ntfy, SMS (Twilio) and
// webhooks. Each channel renders messages in its own language and unit and
// has its own queue, so a slow or failing channel never holds up the others.
package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/config"
	"github.com/lobojoel2003/holdtemp/internal/i18n"
	"github.com/lobojoel2003/holdtemp/internal/temp"
)

// Message is a notification before rendering.
type Message struct {
	Event    string // critical, warning, recovered, info, nudge, summary
	Title    string // i18n key
	Body     string // i18n key
	Args     i18n.Args
	Lines    []Line // extra body lines (summaries)
	Reminder bool   // prefix the title with "Reminder:"
	URL      string // link opened by tapping the notification
}

// Line is one extra rendered body line.
type Line struct {
	Key  string
	Args i18n.Args
}

// Rendered is a message in one language and unit.
type Rendered struct {
	Event string `json:"event"`
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url,omitempty"`
	Time  time.Time
}

// Render renders m with the given options.
func Render(m Message, o i18n.Options, now time.Time) Rendered {
	title := i18n.T(o, m.Title, m.Args)
	if m.Reminder {
		title = i18n.T(o, "reminder", nil) + title
	}
	body := i18n.T(o, m.Body, m.Args)
	for _, l := range m.Lines {
		if body != "" {
			body += "\n"
		}
		body += i18n.T(o, l.Key, l.Args)
	}
	return Rendered{Event: m.Event, Title: title, Body: body, URL: m.URL, Time: now}
}

// Sender delivers rendered messages.
type Sender interface {
	Send(ctx context.Context, r Rendered) error
}

// ChannelInfo describes a configured channel.
type ChannelInfo struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Events   []string `json:"events"`
	Language string   `json:"language"`
}

type channel struct {
	info   ChannelInfo
	sender Sender
	events map[string]bool
	opts   i18n.Options
	queue  chan Rendered
}

// Dispatcher fans messages out to channels.
type Dispatcher struct {
	channels []*channel
	log      *slog.Logger
	now      func() time.Time
	retries  []time.Duration
	wg       sync.WaitGroup
}

// New builds channels from configuration.
func New(cfgs []config.Channel, loc *time.Location, client *http.Client, log *slog.Logger) (*Dispatcher, error) {
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	d := &Dispatcher{log: log, now: time.Now, retries: []time.Duration{5 * time.Second, 30 * time.Second, 2 * time.Minute}}
	for _, c := range cfgs {
		var s Sender
		switch c.Type {
		case "ntfy":
			s = &Ntfy{URL: c.URL, Token: c.Token, Client: client}
		case "twilio":
			s = &Twilio{AccountSID: c.AccountSID, AuthToken: c.AuthToken, From: c.From, To: c.To, Client: client}
		case "webhook":
			s = &Webhook{URL: c.URL, Headers: c.Headers, Client: client}
		default:
			return nil, fmt.Errorf("notify: unknown channel type %q", c.Type)
		}
		u, _ := temp.ParseUnit(c.TempUnit)
		d.Add(ChannelInfo{Name: c.Name, Type: c.Type, Events: c.Events, Language: c.Language}, s, i18n.Options{Lang: c.Language, Unit: u, Loc: loc})
	}
	return d, nil
}

// Add registers a channel (used by New and by tests).
func (d *Dispatcher) Add(info ChannelInfo, s Sender, o i18n.Options) {
	ev := map[string]bool{}
	for _, e := range info.Events {
		ev[e] = true
	}
	d.channels = append(d.channels, &channel{info: info, sender: s, events: ev, opts: o, queue: make(chan Rendered, 256)})
}

// Channels lists the configured channels.
func (d *Dispatcher) Channels() []ChannelInfo {
	out := make([]ChannelInfo, len(d.channels))
	for i, c := range d.channels {
		out[i] = c.info
	}
	return out
}

// Run delivers queued messages until ctx is done.
func (d *Dispatcher) Run(ctx context.Context) {
	for _, c := range d.channels {
		d.wg.Add(1)
		go func(c *channel) {
			defer d.wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case r := <-c.queue:
					d.deliver(ctx, c, r)
				}
			}
		}(c)
	}
	<-ctx.Done()
	d.wg.Wait()
}

func (d *Dispatcher) deliver(ctx context.Context, c *channel, r Rendered) {
	for attempt := 0; ; attempt++ {
		sctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := c.sender.Send(sctx, r)
		cancel()
		if err == nil {
			d.log.Info("notification sent", "channel", c.info.Name, "event", r.Event, "title", r.Title)
			return
		}
		if attempt >= len(d.retries) || ctx.Err() != nil {
			d.log.Error("notification failed", "channel", c.info.Name, "event", r.Event, "err", err)
			return
		}
		d.log.Warn("notification failed, retrying", "channel", c.info.Name, "err", err, "in", d.retries[attempt])
		select {
		case <-ctx.Done():
			return
		case <-time.After(d.retries[attempt]):
		}
	}
}

// Notify queues m for every channel subscribed to its event.
func (d *Dispatcher) Notify(m Message) {
	for _, c := range d.channels {
		if !c.events[m.Event] {
			continue
		}
		select {
		case c.queue <- Render(m, c.opts, d.now()):
		default:
			d.log.Error("notification queue full, dropping", "channel", c.info.Name, "event", m.Event)
		}
	}
}

// Test sends m right away to the named channel (or every channel when name
// is empty) and reports delivery errors.
func (d *Dispatcher) Test(ctx context.Context, name string, m Message) error {
	var errs []error
	found := false
	for _, c := range d.channels {
		if name != "" && c.info.Name != name {
			continue
		}
		found = true
		if err := c.sender.Send(ctx, Render(m, c.opts, d.now())); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", c.info.Name, err))
		}
	}
	if !found {
		if name == "" {
			return errors.New("no notification channels are configured")
		}
		return fmt.Errorf("no channel named %q", name)
	}
	return errors.Join(errs...)
}

// RenderAll renders m in every language and unit, for the app.
func RenderAll(m Message, loc *time.Location, now time.Time) map[string]Rendered {
	out := map[string]Rendered{}
	for _, l := range i18n.Languages {
		for _, u := range []temp.Unit{temp.F, temp.C} {
			out[l+"-"+string(u)] = Render(m, i18n.Options{Lang: l, Unit: u, Loc: loc}, now)
		}
	}
	return out
}

func smsText(r Rendered) string {
	s := r.Title
	if r.Body != "" {
		s += "\n" + r.Body
	}
	if r.URL != "" {
		s += "\n" + r.URL
	}
	return strings.TrimSpace(s)
}
