// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Roles, in increasing order of access.
const (
	RoleNone  = 0
	RoleStaff = 1
	RoleAdmin = 2
)

var roleNames = map[int]string{RoleNone: "none", RoleStaff: "staff", RoleAdmin: "admin"}

const (
	cookieName = "holdtemp_session"
	sessionTTL = 180 * 24 * time.Hour
)

// role returns the access level of a request.
func (s *Server) role(r *http.Request) int {
	staffPIN, adminPIN := s.cfg.Auth.StaffPIN, s.cfg.Auth.AdminPIN
	base := RoleNone
	switch {
	case staffPIN == "" && adminPIN == "":
		return RoleAdmin
	case staffPIN == "":
		base = RoleStaff
	}
	if c, err := r.Cookie(cookieName); err == nil {
		if role, ok := s.verify(c.Value); ok && role > base {
			return role
		}
	}
	return base
}

// sign makes a session cookie. The MAC also covers the PIN that grants the
// role, so changing a PIN signs out every device that used the old one.
func (s *Server) sign(role int, exp time.Time) string {
	payload := fmt.Sprintf("%d.%d", role, exp.Unix())
	m := hmac.New(sha256.New, s.secret)
	m.Write([]byte(payload))
	m.Write([]byte{0})
	m.Write([]byte(s.pinFor(role)))
	return payload + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (s *Server) pinFor(role int) string {
	switch role {
	case RoleAdmin:
		return s.cfg.Auth.AdminPIN
	case RoleStaff:
		return s.cfg.Auth.StaffPIN
	}
	return ""
}

func (s *Server) verify(v string) (int, bool) {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return 0, false
	}
	role, err1 := strconv.Atoi(parts[0])
	exp, err2 := strconv.ParseInt(parts[1], 10, 64)
	if err1 != nil || err2 != nil || time.Now().Unix() > exp {
		return 0, false
	}
	if role != RoleStaff && role != RoleAdmin || s.pinFor(role) == "" {
		return 0, false // that PIN no longer exists
	}
	want := s.sign(role, time.Unix(exp, 0))
	if subtle.ConstantTimeCompare([]byte(want), []byte(v)) != 1 {
		return 0, false
	}
	return role, true
}

func (s *Server) setSession(w http.ResponseWriter, r *http.Request, role int) {
	exp := time.Now().Add(sessionTTL)
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: s.sign(role, exp), Path: "/", Expires: exp,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil,
	})
}

func eq(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// limiter slows down PIN guessing: 5 failures per address locks it out for
// 5 minutes.
type limiter struct {
	mu    sync.Mutex
	fails map[string][]time.Time
}

func (l *limiter) blocked(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	recent := l.fails[ip][:0]
	for _, t := range l.fails[ip] {
		if now.Sub(t) < 5*time.Minute {
			recent = append(recent, t)
		}
	}
	l.fails[ip] = recent
	if len(recent) == 0 {
		delete(l.fails, ip)
	}
	return len(recent) >= 5
}

func (l *limiter) fail(ip string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.fails[ip] = append(l.fails[ip], now)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PIN string `json:"pin"`
	}
	if !decode(w, r, &in) {
		return
	}
	ip, now := clientIP(r), time.Now()
	if s.limit.blocked(ip, now) {
		writeErr(w, http.StatusTooManyRequests, "too many wrong PINs; wait 5 minutes")
		return
	}
	role := RoleNone
	switch {
	case s.cfg.Auth.AdminPIN != "" && eq(in.PIN, s.cfg.Auth.AdminPIN):
		role = RoleAdmin
	case s.cfg.Auth.StaffPIN != "" && eq(in.PIN, s.cfg.Auth.StaffPIN):
		role = RoleStaff
	}
	if role == RoleNone {
		s.limit.fail(ip, now)
		writeErr(w, http.StatusUnauthorized, "wrong PIN")
		return
	}
	s.setSession(w, r, role)
	writeJSON(w, http.StatusOK, map[string]string{"role": roleNames[role]})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	writeJSON(w, http.StatusOK, map[string]string{"role": roleNames[s.role(&http.Request{Header: http.Header{}})]})
}

// need wraps a handler with a minimum role.
func (s *Server) need(role int, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		got := s.role(r)
		if got >= role {
			h(w, r)
			return
		}
		if got == RoleNone {
			writeErr(w, http.StatusUnauthorized, "enter the kitchen PIN")
			return
		}
		writeErr(w, http.StatusForbidden, "an admin PIN is needed for this")
	}
}

// ingestAuth checks the bearer token on ingest endpoints.
func (s *Server) ingestAuth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if len(s.cfg.Auth.IngestTokens) == 0 {
			h(w, r)
			return
		}
		tok := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if tok == "" {
			tok = r.URL.Query().Get("token") // for gateways that cannot set headers
		}
		for _, t := range s.cfg.Auth.IngestTokens {
			if tok != "" && eq(tok, t) {
				h(w, r)
				return
			}
		}
		writeErr(w, http.StatusUnauthorized, "missing or wrong ingest token")
	}
}
