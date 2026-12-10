// SPDX-License-Identifier: AGPL-3.0-or-later

package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Ntfy publishes to an ntfy topic (https://ntfy.sh or a self-hosted
// server). URL is the topic URL, e.g. https://ntfy.sh/my-kitchen.
type Ntfy struct {
	URL    string
	Token  string // access token for protected topics
	Client *http.Client
}

var ntfyPriority = map[string]int{"critical": 5, "warning": 4, "recovered": 3, "nudge": 4, "info": 2, "summary": 2}

// Send publishes using ntfy's JSON API, which keeps UTF-8 titles intact.
func (n *Ntfy) Send(ctx context.Context, r Rendered) error {
	u, err := url.Parse(n.URL)
	if err != nil {
		return err
	}
	path := strings.TrimSuffix(u.Path, "/")
	i := strings.LastIndex(path, "/")
	topic := path[i+1:]
	if topic == "" {
		return fmt.Errorf("ntfy: no topic in %q", n.URL)
	}
	u.Path = path[:i+1]
	payload := map[string]any{
		"topic":    topic,
		"title":    r.Title,
		"message":  r.Body,
		"priority": ntfyPriority[r.Event],
		"tags":     []string{"holdtemp", r.Event},
	}
	if r.URL != "" {
		payload["click"] = r.URL
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if n.Token != "" {
		req.Header.Set("Authorization", "Bearer "+n.Token)
	}
	return do(n.Client, req)
}

// Twilio sends SMS through Twilio's Messages API.
type Twilio struct {
	AccountSID, AuthToken, From string
	To                          []string
	Client                      *http.Client
	APIBase                     string // for tests; default https://api.twilio.com
}

// Send texts every recipient.
func (t *Twilio) Send(ctx context.Context, r Rendered) error {
	base := t.APIBase
	if base == "" {
		base = "https://api.twilio.com"
	}
	endpoint := fmt.Sprintf("%s/2010-04-01/Accounts/%s/Messages.json", base, url.PathEscape(t.AccountSID))
	text := smsText(r)
	var firstErr error
	for _, to := range t.To {
		form := url.Values{"To": {to}, "From": {t.From}, "Body": {text}}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
		if err != nil {
			return err
		}
		req.SetBasicAuth(t.AccountSID, t.AuthToken)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if err := do(t.Client, req); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("sms to %s: %w", maskPhone(to), err)
		}
	}
	return firstErr
}

// Webhook POSTs a JSON document to any URL.
type Webhook struct {
	URL     string
	Headers map[string]string
	Client  *http.Client
}

// Send posts {event, title, body, url, time}.
func (w *Webhook) Send(ctx context.Context, r Rendered) error {
	body, _ := json.Marshal(map[string]any{
		"source": "holdtemp",
		"event":  r.Event,
		"title":  r.Title,
		"body":   r.Body,
		"url":    r.URL,
		"time":   r.Time.UTC().Format(time.RFC3339),
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "holdtemp")
	for k, v := range w.Headers {
		req.Header.Set(k, v)
	}
	return do(w.Client, req)
}

func do(c *http.Client, req *http.Request) error {
	if c == nil {
		c = http.DefaultClient
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("%s: HTTP %d: %s", req.URL.Host, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	return nil
}

func maskPhone(p string) string {
	if len(p) <= 4 {
		return p
	}
	return strings.Repeat("•", len(p)-4) + p[len(p)-4:]
}
