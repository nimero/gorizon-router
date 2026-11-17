package router

import (
	"net/http"
	"strconv"

	"gorizon-router/internal/store"
)

// handleAdminLogs returns the request log history behind the admin session.
func (s *Server) handleAdminLogs(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if s.db == nil {
		writeError(w, http.StatusServiceUnavailable, "logs_disabled", "database is not configured")
		return
	}

	query := r.URL.Query()
	filter := store.LogFilter{
		Model:     query.Get("model"),
		ClientIP:  query.Get("client_ip"),
		CacheOnly: query.Get("cache") == "1" || query.Get("cache") == "true",
	}
	if limit, err := strconv.Atoi(query.Get("limit")); err == nil {
		filter.Limit = limit
	}
	if status, err := strconv.Atoi(query.Get("status")); err == nil {
		filter.Status = status
	}
	if keyID, err := strconv.ParseInt(query.Get("client_key_id"), 10, 64); err == nil {
		filter.ClientKeyID = keyID
	}
	if keyID, err := strconv.ParseInt(query.Get("provider_key_id"), 10, 64); err == nil {
		filter.ProviderKeyID = keyID
	}

	events, err := store.QueryLogs(r.Context(), s.db, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "logs_unavailable", "could not read the request logs")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": events})
}
