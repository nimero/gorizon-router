package router

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"gorizon-router/internal/adminauth"
	"gorizon-router/internal/clientip"
	"gorizon-router/internal/store"
)

// adminCSP is the content policy for every admin response. Fonts and styles
// load from the binary, and the SSE stream connects to the same origin.
const adminCSP = "default-src 'self'; img-src 'self' data:; style-src 'self'; font-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"

func adminSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/admin") {
			header := w.Header()
			header.Set("Content-Security-Policy", adminCSP)
			header.Set("X-Content-Type-Options", "nosniff")
			header.Set("Referrer-Policy", "no-referrer")
			header.Set("X-Frame-Options", "DENY")
		}
		next.ServeHTTP(w, r)
	})
}

// isAdmin reports a valid session cookie.
func (s *Server) isAdmin(r *http.Request) bool {
	if s.adminAuth != nil {
		if cookie, err := r.Cookie(adminauth.CookieName); err == nil && s.adminAuth.Verify(cookie.Value) {
			return true
		}
	}
	return false
}

// requireAdmin accepts a valid session cookie.
func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if s.isAdmin(r) {
		return true
	}
	writeError(w, http.StatusUnauthorized, "invalid_admin_token", "admin session required")
	return false
}

// handleAdminSession tells the UI whether a session exists without a 401.
func (s *Server) handleAdminSession(w http.ResponseWriter, r *http.Request) {
	language := ""
	if s.db != nil {
		if value, err := store.GetSetting(r.Context(), s.db, languageSetting); err == nil {
			language = value
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated":  s.isAdmin(r),
		"login_enabled":  s.adminAuth != nil && s.adminAuth.Configured(),
		"setup_required": s.setupRequired(),
		"language":       language,
	})
}

// handleAdminLogin verifies the password and sets the HttpOnly session cookie.
func (s *Server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	if !s.adminOriginAllowed(r) {
		writeError(w, http.StatusForbidden, "cross_origin_admin_request", "cross-origin admin requests are not allowed")
		return
	}
	if s.adminAuth == nil || !s.adminAuth.Configured() {
		writeError(w, http.StatusConflict, "setup_required", "the admin password is not configured")
		return
	}
	ip := s.clientIPString(r)
	if !s.adminAuth.Reserve(ip) {
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "too many failed logins")
		return
	}

	var payload struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid login body")
		return
	}
	if !s.adminAuth.CheckPassword(payload.Password) {
		writeError(w, http.StatusUnauthorized, "invalid_password", "invalid password")
		return
	}
	switch s.checkSecondFactor(r.Context(), payload.Code) {
	case secondFactorMissing:
		s.adminAuth.Release(ip)
		writeError(w, http.StatusUnauthorized, "totp_required", "enter the authentication code")
		return
	case secondFactorWrong:
		writeError(w, http.StatusUnauthorized, "invalid_totp", "invalid authentication code")
		return
	case secondFactorLocked:
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "too many wrong authentication codes")
		return
	case secondFactorUnavailable:
		writeError(w, http.StatusInternalServerError, "totp_unavailable", "the second factor could not be checked")
		return
	}
	token, ok := s.adminAuth.IssueSession()
	if !ok {
		writeError(w, http.StatusInternalServerError, "session_failed", "could not create the admin session")
		return
	}
	s.adminAuth.RecordSuccess(ip)

	s.setAdminCookie(w, r, token)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// adminCookieSecure marks the session cookie Secure when TLS terminates here
// or when a trusted reverse proxy reports an HTTPS client connection.
func (s *Server) adminCookieSecure(r *http.Request) bool {
	if s.cookieSecure || r.TLS != nil {
		return true
	}
	if s.clientIP == nil || !s.clientIP.Trusted(clientip.Peer(r)) {
		return false
	}
	proto := r.Header.Get("X-Forwarded-Proto")
	if comma := strings.IndexByte(proto, ','); comma >= 0 {
		proto = proto[:comma]
	}
	return strings.EqualFold(strings.TrimSpace(proto), "https")
}

func (s *Server) setAdminCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     adminauth.CookieName,
		Value:    token,
		Path:     "/admin",
		HttpOnly: true,
		Secure:   s.adminCookieSecure(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(s.adminAuth.TTL().Seconds()),
	})
}

// handleAdminLogout ends every session and clears the cookie. Only a valid
// session advances the epoch, so cross-site requests cannot log the admin out.
func (s *Server) handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	if !s.adminOriginAllowed(r) {
		writeError(w, http.StatusForbidden, "cross_origin_admin_request", "cross-origin admin requests are not allowed")
		return
	}
	if s.adminAuth != nil && s.isAdmin(r) {
		version := s.adminAuth.SessionVersion() + 1
		if s.writeDB() != nil {
			if err := store.SetSetting(r.Context(), s.writeDB(), "admin_session_epoch", fmt.Sprint(version)); err != nil {
				slog.Error("admin: persist logout epoch", "error", err)
			}
		}
		s.adminAuth.SetSessionVersion(version)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     adminauth.CookieName,
		Path:     "/admin",
		HttpOnly: true,
		Secure:   s.adminCookieSecure(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// clientIPString is the resolved address used for login throttling and logs.
func (s *Server) clientIPString(r *http.Request) string {
	if s.clientIP != nil {
		if ip := s.clientIP.ClientIP(r.RemoteAddr, r.Header); ip != nil {
			return ip.String()
		}
	}
	return remoteIP(r)
}

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// handleLiveLogs streams request events as SSE for an authenticated admin.
func (s *Server) handleLiveLogs(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if s.live == nil {
		writeError(w, http.StatusServiceUnavailable, "live_tail_disabled", "live tail is not configured")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming_unsupported", "streaming is unsupported")
		return
	}

	events, stop := s.live.Subscribe()
	defer stop()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	// An initial comment gives a buffering proxy bytes to forward before the
	// first request event arrives.
	_, _ = io.WriteString(w, ": connected\n\n")
	flusher.Flush()

	keepalive := time.NewTicker(15 * time.Second)
	defer keepalive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepalive.C:
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case event, open := <-events:
			if !open {
				return
			}
			data, err := json.Marshal(event)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
