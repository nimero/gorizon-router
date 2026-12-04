package router

import (
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"rsc.io/qr"

	"gorizon-router/internal/store"
	"gorizon-router/internal/totp"
)

const (
	totpIssuer        = "Gorizon"
	totpAccount       = "admin"
	totpRecoveryCount = 10
	totpPendingTTL    = 10 * time.Minute
)

type secondFactor int

const (
	secondFactorOK secondFactor = iota
	secondFactorMissing
	secondFactorWrong
	secondFactorLocked
	secondFactorUnavailable
)

// pendingTOTP is a secret that was shown to the admin but not yet confirmed
// with a code. It lives in memory only, so an abandoned setup leaves no trace.
type pendingTOTP struct {
	secret string
	until  time.Time
}

// checkSecondFactor consumes a code and passes when the factor is off. It reads
// the database each time, so disable-2fa works without a restart.
func (s *Server) checkSecondFactor(ctx context.Context, input string) secondFactor {
	if s.db == nil {
		return secondFactorOK
	}
	state, stored, err := store.LoadAdminTOTP(ctx, s.db)
	if err != nil {
		slog.Error("admin: load second factor", "error", err)
		return secondFactorUnavailable
	}
	if state == nil {
		return secondFactorOK
	}
	input = strings.TrimSpace(input)
	if input == "" {
		return secondFactorMissing
	}
	if !s.adminAuth.CodeAllowed() {
		return secondFactorLocked
	}
	next := *state
	if step, ok := totp.Match(state.Secret, input, s.now(), state.LastStep); ok {
		next.LastStep = step
	} else if index, ok := totp.MatchRecovery(state.Recovery, input); ok {
		next.Recovery = append(append([]string{}, state.Recovery[:index]...), state.Recovery[index+1:]...)
	} else {
		s.adminAuth.RecordCodeFailure()
		return secondFactorWrong
	}
	swapped, err := store.SwapAdminTOTP(ctx, s.writeDB(), stored, next)
	if err != nil {
		slog.Error("admin: consume second factor", "error", err)
		return secondFactorUnavailable
	}
	if !swapped {
		return secondFactorWrong
	}
	return secondFactorOK
}

func (s *Server) adminTOTPReady(w http.ResponseWriter, r *http.Request) bool {
	if !s.adminDB(w, r) {
		return false
	}
	if s.adminAuth == nil {
		writeError(w, http.StatusServiceUnavailable, "admin_disabled", "admin login is not configured")
		return false
	}
	return true
}

// confirmPassword stops a borrowed session from locking the owner out. It
// answers 403 because the UI treats 401 as a sign-out.
func (s *Server) confirmPassword(w http.ResponseWriter, r *http.Request, password string) (string, bool) {
	ip := s.clientIPString(r)
	if !s.adminAuth.Reserve(ip) {
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "too many failed attempts")
		return ip, false
	}
	if !s.adminAuth.CheckPassword(password) {
		writeError(w, http.StatusForbidden, "invalid_password", "the current password is incorrect")
		return ip, false
	}
	return ip, true
}

func (s *Server) handleAdminTOTPStatus(w http.ResponseWriter, r *http.Request) {
	if !s.adminTOTPReady(w, r) {
		return
	}
	state, _, err := store.LoadAdminTOTP(r.Context(), s.db)
	if err != nil {
		slog.Error("admin: load second factor", "error", err)
		writeError(w, http.StatusInternalServerError, "totp_unavailable", "the second factor could not be read")
		return
	}
	left := 0
	if state != nil {
		left = len(state.Recovery)
	}
	writeJSON(w, http.StatusOK, map[string]any{"enabled": state != nil, "recovery_left": left})
}

func (s *Server) handleAdminTOTPSetup(w http.ResponseWriter, r *http.Request) {
	if !s.adminTOTPReady(w, r) {
		return
	}
	var payload struct {
		Password string `json:"password"`
	}
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	ip, ok := s.confirmPassword(w, r, payload.Password)
	if !ok {
		return
	}
	s.adminAuth.RecordSuccess(ip)
	state, _, err := store.LoadAdminTOTP(r.Context(), s.db)
	if err != nil {
		slog.Error("admin: load second factor", "error", err)
		writeError(w, http.StatusInternalServerError, "totp_unavailable", "the second factor could not be read")
		return
	}
	if state != nil {
		writeError(w, http.StatusConflict, "totp_already_enabled", "two-factor authentication is already on")
		return
	}
	secret, err := totp.NewSecret()
	if err != nil {
		slog.Error("admin: new second factor secret", "error", err)
		writeError(w, http.StatusInternalServerError, "totp_setup_failed", "could not create the secret")
		return
	}
	uri := totp.URI(secret, totpIssuer, totpAccount)
	code, err := qr.Encode(uri, qr.M)
	if err != nil {
		slog.Error("admin: encode second factor qr", "error", err)
		writeError(w, http.StatusInternalServerError, "totp_setup_failed", "could not create the QR code")
		return
	}
	s.totpMu.Lock()
	s.totpPending = pendingTOTP{secret: secret, until: s.now().Add(totpPendingTTL)}
	s.totpMu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"secret": secret,
		"uri":    uri,
		"qr":     "data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG()),
	})
}

// handleAdminTOTPEnable turns the second factor on once the app proves it holds
// the secret, ends other sessions and returns the recovery codes once.
func (s *Server) handleAdminTOTPEnable(w http.ResponseWriter, r *http.Request) {
	if !s.adminTOTPReady(w, r) {
		return
	}
	var payload struct {
		Code string `json:"code"`
	}
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	s.totpMu.Lock()
	defer s.totpMu.Unlock()
	if s.totpPending.secret == "" || !s.now().Before(s.totpPending.until) {
		writeError(w, http.StatusConflict, "totp_setup_expired", "start the setup again")
		return
	}
	step, ok := totp.Match(s.totpPending.secret, strings.TrimSpace(payload.Code), s.now(), 0)
	if !ok {
		writeError(w, http.StatusForbidden, "invalid_totp", "invalid authentication code")
		return
	}
	codes, hashes, err := totp.NewRecoveryCodes(totpRecoveryCount)
	if err != nil {
		slog.Error("admin: new recovery codes", "error", err)
		writeError(w, http.StatusInternalServerError, "totp_setup_failed", "could not create recovery codes")
		return
	}
	version := s.adminAuth.SessionVersion() + 1
	state := store.AdminTOTP{Secret: s.totpPending.secret, LastStep: step, Recovery: hashes}
	if err := store.EnableAdminTOTP(r.Context(), s.writeDB(), state, fmt.Sprint(version)); err != nil {
		slog.Error("admin: enable second factor", "error", err)
		writeError(w, http.StatusInternalServerError, "totp_save_failed", "could not enable two-factor authentication")
		return
	}
	s.totpPending = pendingTOTP{}
	s.adminAuth.SetSessionVersion(version)
	if token, ok := s.adminAuth.IssueSession(); ok {
		s.setAdminCookie(w, r, token)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": codes})
}

// handleAdminTOTPDisable needs the password and a current or recovery code.
func (s *Server) handleAdminTOTPDisable(w http.ResponseWriter, r *http.Request) {
	if !s.adminTOTPReady(w, r) {
		return
	}
	var payload struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	ip, ok := s.confirmPassword(w, r, payload.Password)
	if !ok {
		return
	}
	switch s.checkSecondFactor(r.Context(), payload.Code) {
	case secondFactorMissing, secondFactorWrong:
		writeError(w, http.StatusForbidden, "invalid_totp", "invalid authentication code")
		return
	case secondFactorLocked:
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "too many wrong authentication codes")
		return
	case secondFactorUnavailable:
		writeError(w, http.StatusInternalServerError, "totp_unavailable", "the second factor could not be checked")
		return
	}
	s.adminAuth.RecordSuccess(ip)
	if _, err := store.DisableAdminTOTP(r.Context(), s.writeDB()); err != nil {
		slog.Error("admin: disable second factor", "error", err)
		writeError(w, http.StatusInternalServerError, "totp_save_failed", "could not disable two-factor authentication")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
