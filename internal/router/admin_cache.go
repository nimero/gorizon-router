package router

import (
	"log/slog"
	"net/http"
)

func (s *Server) handleAdminCacheClear(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	if s.responses == nil {
		writeError(w, http.StatusNotFound, "cache_unavailable", "the response cache is not enabled")
		return
	}
	removed, err := s.responses.Clear(r.Context())
	if err != nil {
		slog.Error("admin: clear response cache failed", "error", err)
		writeError(w, http.StatusInternalServerError, "cache_clear_failed", "could not clear the response cache")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": removed})
}
