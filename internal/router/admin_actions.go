package router

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/store"
)

const languageSetting = "ui_language"

// handleAdminLanguage persists the admin interface language.
func (s *Server) handleAdminLanguage(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	var payload struct {
		Value string `json:"value"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_language", "language body must be valid JSON")
		return
	}
	if payload.Value != "en" && payload.Value != "ru" {
		writeError(w, http.StatusBadRequest, "invalid_language", "language must be en or ru")
		return
	}
	if err := store.SetSetting(r.Context(), s.db, languageSetting, payload.Value); err != nil {
		writeError(w, http.StatusInternalServerError, "language_save_failed", "could not save the language")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "language": payload.Value})
}

func (s *Server) handleAdminKeyReset(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	providerID, providerErr := strconv.ParseInt(chi.URLParam(r, "providerID"), 10, 64)
	keyID, keyErr := strconv.ParseInt(chi.URLParam(r, "keyID"), 10, 64)
	if providerErr != nil || keyErr != nil || providerID <= 0 || keyID <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_key", "provider and key ids must be positive")
		return
	}

	updated, err := store.ResetProviderKey(r.Context(), s.db, providerID, keyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "key_reset_failed", "could not reset the provider key")
		return
	}
	if !updated {
		writeError(w, http.StatusNotFound, "key_not_found", "provider key not found")
		return
	}
	if s.keys != nil {
		s.keys.SetStatus(providerID, keyID, domain.KeyActive, time.Time{})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
