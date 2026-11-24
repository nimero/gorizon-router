package router

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"gorizon-router/internal/store"
	"gorizon-router/internal/webui"
)

const (
	setupPasswordMin = 8
	setupPasswordMax = 72
)

func (s *Server) setupRequired() bool {
	return s.adminAuth == nil || s.adminAuth.SetupRequired()
}

// logSetupLink prints the one-time setup URL. A token is generated on first
// startup and regenerated after expiry, never written to the database.
func (s *Server) logSetupLink(r *http.Request) {
	if s.adminAuth == nil || !s.adminAuth.SetupRequired() {
		return
	}
	token, fresh := s.adminAuth.SetupToken()
	if !fresh || token == "" {
		return
	}
	scheme := "http"
	if r != nil && r.TLS != nil {
		scheme = "https"
	}
	host := "localhost:8080"
	if r != nil && r.Host != "" {
		host = r.Host
	}
	slog.Warn("gorizon: admin setup is required", "url", scheme+"://"+host+"/admin/setup?token="+token)
}

func (s *Server) handleAdminSetupPage(w http.ResponseWriter, r *http.Request) {
	if !s.setupRequired() {
		http.Redirect(w, r, "/admin/", http.StatusFound)
		return
	}
	s.logSetupLink(r)
	webui.Index().ServeHTTP(w, r)
}

func (s *Server) handleAdminSetup(w http.ResponseWriter, r *http.Request) {
	if !s.setupRequired() {
		writeError(w, http.StatusConflict, "already_configured", "the admin password is already configured")
		return
	}
	if !s.adminOriginAllowed(r) {
		writeError(w, http.StatusForbidden, "cross_origin_admin_request", "cross-origin admin requests are not allowed")
		return
	}
	if s.writeDB() == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unavailable", "database is not configured")
		return
	}
	ip := s.clientIPString(r)
	if !s.adminAuth.Reserve(ip) {
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "too many failed setup attempts")
		return
	}

	var payload struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "request body must be valid JSON")
		return
	}
	if len(payload.Password) < setupPasswordMin || len(payload.Password) > setupPasswordMax {
		writeError(w, http.StatusBadRequest, "weak_password", "the new password must be 8 to 72 bytes")
		return
	}
	if !s.adminAuth.ConsumeSetupToken(strings.TrimSpace(payload.Token)) {
		writeError(w, http.StatusUnauthorized, "invalid_setup_token", "the setup token is invalid or expired")
		return
	}
	digest, err := bcrypt.GenerateFromPassword([]byte(payload.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "password_hash_failed", "could not store the password")
		return
	}
	if err := store.SetSetting(r.Context(), s.writeDB(), "admin_password_hash", string(digest)); err != nil {
		slog.Error("admin setup: store password hash", "error", err)
		writeError(w, http.StatusInternalServerError, "password_store_failed", "could not store the password")
		return
	}
	s.adminAuth.SetPasswordHash(digest)
	s.adminAuth.RecordSuccess(ip)
	token, ok := s.adminAuth.Login(payload.Password)
	if !ok {
		writeError(w, http.StatusInternalServerError, "session_failed", "could not create the admin session")
		return
	}
	s.setAdminCookie(w, r, token)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
