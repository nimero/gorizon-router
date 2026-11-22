package router

import (
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"

	"gorizon-router/internal/store"
)

func reservedSetting(key string) bool {
	return key == "admin_password_hash" || key == "admin_jwt_secret" || key == "admin_session_epoch"
}

func (s *Server) handleAdminSettingCreate(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	var payload struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	if reservedSetting(payload.Key) {
		writeError(w, http.StatusForbidden, "setting_reserved", "this setting is managed by a dedicated endpoint")
		return
	}
	if err := store.ValidateSetting(payload.Key, payload.Value); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_setting", err.Error())
		return
	}
	if sensitiveSetting(payload.Key) && payload.Value == redactedValue {
		writeError(w, http.StatusBadRequest, "redacted_value", "the redacted placeholder cannot be stored")
		return
	}
	if err := store.CreateSetting(r.Context(), s.writeDB(), payload.Key, payload.Value); err != nil {
		writeError(w, http.StatusBadRequest, "setting_create_failed", err.Error())
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true})
}

func (s *Server) handleAdminSettingUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	key := chi.URLParam(r, "key")
	if reservedSetting(key) {
		writeError(w, http.StatusForbidden, "setting_reserved", "this setting is managed by a dedicated endpoint")
		return
	}
	var payload struct {
		Value string `json:"value"`
	}
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	if err := store.ValidateSetting(key, payload.Value); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_setting", err.Error())
		return
	}
	if sensitiveSetting(key) && payload.Value == redactedValue {
		writeError(w, http.StatusBadRequest, "redacted_value", "the redacted placeholder cannot be stored")
		return
	}
	if err := store.SetSetting(r.Context(), s.writeDB(), key, payload.Value); err != nil {
		writeError(w, http.StatusInternalServerError, "setting_update_failed", "could not save the setting")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminSettingDelete(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	key := chi.URLParam(r, "key")
	if reservedSetting(key) {
		writeError(w, http.StatusForbidden, "setting_reserved", "this setting is managed by a dedicated endpoint")
		return
	}
	deleted, err := store.DeleteSetting(r.Context(), s.writeDB(), key)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "setting_delete_failed", "could not delete the setting")
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "setting_not_found", "setting not found")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminPasswordChange(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	if s.adminAuth == nil {
		writeError(w, http.StatusServiceUnavailable, "admin_disabled", "admin login is not configured")
		return
	}
	var payload struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	ip := s.clientIPString(r)
	if !s.adminAuth.Reserve(ip) {
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "too many failed attempts")
		return
	}
	if !s.adminAuth.CheckPassword(payload.CurrentPassword) {
		writeError(w, http.StatusUnauthorized, "invalid_password", "the current password is incorrect")
		return
	}
	s.adminAuth.RecordSuccess(ip)
	if len(payload.NewPassword) < 8 || len(payload.NewPassword) > 72 {
		writeError(w, http.StatusBadRequest, "weak_password", "the new password must be 8 to 72 bytes")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(payload.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "password_hash_failed", "could not hash the password")
		return
	}
	version := s.adminAuth.SessionVersion() + 1
	if err := store.SetSetting(r.Context(), s.writeDB(), "admin_session_epoch", fmt.Sprint(version)); err != nil {
		writeError(w, http.StatusInternalServerError, "password_save_failed", "could not revoke existing sessions")
		return
	}
	s.adminAuth.SetSessionVersion(version)
	if err := store.SetSetting(r.Context(), s.writeDB(), "admin_password_hash", string(hash)); err != nil {
		writeError(w, http.StatusInternalServerError, "password_save_failed", "could not save the password")
		return
	}
	s.adminAuth.SetPasswordHash(hash)
	if token, ok := s.adminAuth.Login(payload.NewPassword); ok {
		s.setAdminCookie(w, token)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
