// SPDX-License-Identifier: AGPL-3.0-or-later

// Package web serves the Holdtemp app, its JSON API, live events and the
// printable report.
package web

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/lobojoel2003/holdtemp/internal/config"
	"github.com/lobojoel2003/holdtemp/internal/hub"
	"github.com/lobojoel2003/holdtemp/internal/version"
	webfs "github.com/lobojoel2003/holdtemp/web"
)

// Server is the HTTP front end.
type Server struct {
	hub    *hub.Hub
	cfg    *config.Config
	log    *slog.Logger
	secret []byte
	limit  *limiter
	static fs.FS
	// Info is extra status shown in the app (BLE/MQTT state, channels).
	Info func() map[string]any
	// TestNotify sends a test message to one channel, or all when empty.
	TestNotify func(ctx context.Context, channel string) error
}

// New creates the server. The session secret comes from the config or is
// generated once and kept in the database.
func New(ctx context.Context, h *hub.Hub, log *slog.Logger) (*Server, error) {
	s := &Server{hub: h, cfg: h.Config(), log: log, limit: &limiter{fails: map[string][]time.Time{}}}
	secret := s.cfg.Auth.SessionSecret
	if secret == "" {
		settings, err := h.Store().Settings(ctx)
		if err != nil {
			return nil, err
		}
		secret = settings["session.secret"]
		if secret == "" {
			b := make([]byte, 32)
			if _, err := rand.Read(b); err != nil {
				return nil, err
			}
			secret = hex.EncodeToString(b)
			if err := h.Store().SetSetting(ctx, "session.secret", secret); err != nil {
				return nil, err
			}
		}
	}
	s.secret = []byte(secret)
	static, err := fs.Sub(webfs.FS, "static")
	if err != nil {
		return nil, err
	}
	s.static = static
	return s, nil
}

// Handler returns the root handler.
func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	staff := func(h http.HandlerFunc) http.HandlerFunc { return s.need(RoleStaff, h) }
	admin := func(h http.HandlerFunc) http.HandlerFunc { return s.need(RoleAdmin, h) }

	m.HandleFunc("GET /healthz", s.handleHealth)
	m.HandleFunc("GET /api/v1/status", s.handleStatus)
	m.HandleFunc("POST /api/v1/login", s.handleLogin)
	m.HandleFunc("POST /api/v1/logout", s.handleLogout)

	m.HandleFunc("GET /api/v1/events", staff(s.handleEvents))
	m.HandleFunc("GET /api/v1/units", staff(s.handleUnits))
	m.HandleFunc("POST /api/v1/units", admin(s.handleCreateUnit))
	m.HandleFunc("PUT /api/v1/units/{id}", admin(s.handleUpdateUnit))
	m.HandleFunc("DELETE /api/v1/units/{id}", admin(s.handleArchiveUnit))
	m.HandleFunc("GET /api/v1/units/{id}/series", staff(s.handleSeries))
	m.HandleFunc("GET /api/v1/sensors", staff(s.handleSensors))
	m.HandleFunc("PUT /api/v1/sensors/{id}", admin(s.handleUpdateSensor))
	m.HandleFunc("GET /api/v1/checks", staff(s.handleChecks))
	m.HandleFunc("POST /api/v1/checks", staff(s.handleLogCheck))
	m.HandleFunc("GET /api/v1/cooling", staff(s.handleCooling))
	m.HandleFunc("POST /api/v1/cooling", staff(s.handleStartCooling))
	m.HandleFunc("GET /api/v1/cooling/{id}", staff(s.handleBatch))
	m.HandleFunc("POST /api/v1/cooling/{id}/temps", staff(s.handleCoolingTemp))
	m.HandleFunc("POST /api/v1/cooling/{id}/resolve", staff(s.handleResolveCooling))
	m.HandleFunc("GET /api/v1/alerts", staff(s.handleAlerts))
	m.HandleFunc("POST /api/v1/alerts/{id}/ack", staff(s.handleAck))
	m.HandleFunc("GET /api/v1/settings", staff(s.handleSettings))
	m.HandleFunc("PUT /api/v1/settings", admin(s.handleUpdateSettings))
	m.HandleFunc("POST /api/v1/notify/test", admin(s.handleTestNotify))
	m.HandleFunc("GET /api/v1/export/{file}", staff(s.handleExport))
	m.HandleFunc("GET /report", staff(s.handleReport))

	m.HandleFunc("POST /api/v1/ingest", s.ingestAuth(s.handleIngest))
	m.HandleFunc("POST /api/v1/ingest/ruuvi-gateway", s.ingestAuth(s.handleIngestRuuviGateway))
	m.HandleFunc("POST /api/v1/ingest/ruuvi-station", s.ingestAuth(s.handleIngestRuuviStation))

	m.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { writeErr(w, http.StatusNotFound, "no such endpoint") })
	m.HandleFunc("/", s.handleStatic)
	return s.middleware(m)
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Frame-Options", "DENY")
		if r.URL.Path == "/report" {
			h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; img-src 'self' data:")
		} else {
			h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; connect-src 'self'; manifest-src 'self'; worker-src 'self'")
		}
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		}
		start := time.Now()
		rw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(rw, r)
		if !strings.HasPrefix(r.URL.Path, "/api/v1/events") {
			s.log.Debug("http", "method", r.Method, "path", r.URL.Path, "status", rw.status, "took", time.Since(start))
		}
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// ---------- helpers ----------

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	switch {
	case hub.IsValidation(err):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, hub.ErrNotFound):
		writeErr(w, http.StatusNotFound, "not found")
	default:
		s.log.Error("request failed", "err", err)
		writeErr(w, http.StatusInternalServerError, "internal error")
	}
}

// decode reads a JSON body. Requiring a JSON content type keeps plain HTML
// forms on other sites from posting to the hub.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		writeErr(w, http.StatusUnsupportedMediaType, "send JSON (Content-Type: application/json)")
		return false
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "bad JSON: "+err.Error())
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "bad id")
		return 0, false
	}
	return id, true
}

// dateRange reads from/to (YYYY-MM-DD, inclusive) in the kitchen's time
// zone; the default is the last `days` days including today.
func (s *Server) dateRange(r *http.Request, days int) (time.Time, time.Time, error) {
	loc := s.hub.Kitchen().Location()
	now := s.hub.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	to := today.AddDate(0, 0, 1)
	from := to.AddDate(0, 0, -days)
	q := r.URL.Query()
	if v := q.Get("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 400 {
			return from, to, errors.New("days must be 1–400")
		}
		from = to.AddDate(0, 0, -n)
	}
	if v := q.Get("from"); v != "" {
		t, err := time.ParseInLocation("2006-01-02", v, loc)
		if err != nil {
			return from, to, errors.New("from must be YYYY-MM-DD")
		}
		from = t
	}
	if v := q.Get("to"); v != "" {
		t, err := time.ParseInLocation("2006-01-02", v, loc)
		if err != nil {
			return from, to, errors.New("to must be YYYY-MM-DD")
		}
		to = t.AddDate(0, 0, 1)
	}
	if !from.Before(to) {
		return from, to, errors.New("from must be on or before to")
	}
	if to.Sub(from) > 400*24*time.Hour {
		return from, to, errors.New("at most 400 days at a time")
	}
	return from, to, nil
}

// ---------- static app ----------

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	p := strings.TrimPrefix(r.URL.Path, "/")
	if p == "" {
		p = "index.html"
	}
	f, err := s.static.Open(p)
	if err != nil {
		// Unknown paths get the app shell (hash routing makes this rare).
		p = "index.html"
		if f, err = s.static.Open(p); err != nil {
			http.NotFound(w, r)
			return
		}
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}
	switch {
	case p == "index.html" || p == "sw.js" || p == "manifest.webmanifest":
		w.Header().Set("Cache-Control", "no-cache")
	default:
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}
	if p == "manifest.webmanifest" {
		w.Header().Set("Content-Type", "application/manifest+json")
	}
	if p == "index.html" {
		b, _ := io.ReadAll(f)
		// Cache-bust assets per release.
		html := strings.ReplaceAll(string(b), "{{VERSION}}", version.Version+"-"+version.Build)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, html)
		return
	}
	http.ServeContent(w, r, p, st.ModTime(), f.(io.ReadSeeker))
}

// ---------- health and status ----------

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.hub.Store().Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "database unreachable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": version.Version})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	role := s.role(r)
	st := map[string]any{
		"version":     version.Version,
		"build":       version.Build,
		"commit":      version.Short(),
		"server_time": s.hub.Now(),
		"role":        roleNames[role],
		"auth": map[string]bool{
			"staff_pin": s.cfg.Auth.StaffPIN != "",
			"admin_pin": s.cfg.Auth.AdminPIN != "",
		},
		"profiles": map[string][]hub.Stage{"cooked": hub.Stages("cooked"), "ambient": hub.Stages("ambient")},
	}
	if role >= RoleStaff {
		st["kitchen"] = s.hub.Settings()
		st["timezone"] = zoneName(s.hub.Kitchen().Location())
		st["database"] = s.hub.Store().Dialect()
		st["check_times"] = s.cfg.Report.CheckTimes
		if s.Info != nil {
			for k, v := range s.Info() {
				st[k] = v
			}
		}
	}
	writeJSON(w, http.StatusOK, st)
}

// zoneName returns an IANA zone name the browser understands, or "" to use
// the browser's own zone. Go calls the system zone "Local".
func zoneName(loc *time.Location) string {
	if n := loc.String(); n != "Local" {
		return n
	}
	if tz := os.Getenv("TZ"); tz != "" {
		if _, err := time.LoadLocation(tz); err == nil {
			return tz
		}
	}
	if target, err := os.Readlink("/etc/localtime"); err == nil {
		if i := strings.Index(target, "zoneinfo/"); i >= 0 {
			return target[i+len("zoneinfo/"):]
		}
	}
	return ""
}

// ---------- live events ----------

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	events, cancel := s.hub.Bus().Subscribe()
	defer cancel()
	fmt.Fprintf(w, "retry: 3000\nevent: hello\ndata: {\"version\":%q}\n\n", version.Version)
	fl.Flush()
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			io.WriteString(w, ": ping\n\n")
			fl.Flush()
		case e, ok := <-events:
			if !ok {
				return
			}
			b, err := json.Marshal(e.Data)
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Type, b)
			fl.Flush()
		}
	}
}
