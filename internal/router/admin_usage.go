package router

import (
	"log/slog"
	"net/http"
	"strconv"

	"gorizon-router/internal/store"
)

const (
	defaultUsageDays = 30
	maxUsageDays     = 366
)

func (s *Server) handleAdminUsage(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	days := defaultUsageDays
	if raw := r.URL.Query().Get("days"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > maxUsageDays {
			writeError(w, http.StatusBadRequest, "invalid_days", "days must be from 1 to 366")
			return
		}
		days = parsed
	}
	keys, models, err := store.Usage(r.Context(), s.db, s.now(), days)
	if err != nil {
		slog.Error("admin: usage", "error", err)
		writeError(w, http.StatusInternalServerError, "usage_unavailable", "could not read usage")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"days": days, "keys": keys, "models": models, "currency": s.CurrencyBase()})
}
