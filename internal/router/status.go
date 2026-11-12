package router

import (
	"net/http"
	"runtime"
	"time"
)

const version = "0.1.0-dev"

// handleAdminStatus reports real process telemetry for the dashboard.
func (s *Server) handleAdminStatus(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	alive, total := 0, 0
	if s.proxies != nil {
		alive, total = s.proxies.Stats()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":        version,
		"uptime_seconds": int64(time.Since(s.started).Seconds()),
		"rss_bytes":      mem.Sys,
		"models":         len(s.cache.ListModels()),
		"combos":         len(s.cache.ListCombos()),
		"proxies_alive":  alive,
		"proxies_total":  total,
	})
}
