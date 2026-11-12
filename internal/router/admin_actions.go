package router

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/store"
)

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
