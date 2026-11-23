package router

import (
	"log/slog"
	"net/http"
	"runtime"
	"time"

	"gorizon-router/internal/buildinfo"
	"gorizon-router/internal/store"
)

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

	stats := store.DashboardStats{}
	if s.db != nil {
		loaded, err := store.LoadDashboardStats(r.Context(), s.db, s.now())
		if err != nil {
			slog.Warn("admin: dashboard stats failed", "error", err)
		} else {
			stats = loaded
		}
	}
	cacheHitRate := 0.0
	if stats.Requests24h > 0 {
		cacheHitRate = float64(stats.CacheHits24h) / float64(stats.Requests24h)
	}

	currencyCode := ""
	s.moneyMu.RLock()
	if s.money != nil {
		currencyCode = s.money.Base()
	}
	s.moneyMu.RUnlock()

	breakers := map[string]any{}
	if s.breaker != nil {
		for _, provider := range s.cache.ListProviders() {
			snapshot := s.breaker.Snapshot(provider.ID)
			breakers[provider.Name] = map[string]any{
				"state":         snapshot.State.String(),
				"trips":         snapshot.Trips,
				"retry_after_s": int64(snapshot.RetryAfter.Seconds()),
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"version":              buildinfo.Version,
		"uptime_seconds":       int64(time.Since(s.started).Seconds()),
		"rss_bytes":            mem.Sys,
		"goroutines":           runtime.NumGoroutine(),
		"models":               len(s.cache.ListModels()),
		"combos":               len(s.cache.ListCombos()),
		"proxies_alive":        alive,
		"proxies_total":        total,
		"requests_24h":         stats.Requests24h,
		"rpm":                  stats.RPM,
		"cost_24h":             stats.Cost24h,
		"saved_cost_24h":       stats.SavedCost24h,
		"cache_hit_rate":       cacheHitRate,
		"avg_ttft_ms":          stats.AvgTTFTms,
		"active_client_keys":   stats.ActiveClientKeys,
		"active_provider_keys": stats.ActiveProviderKeys,
		"currency":             currencyCode,
		"skipped_rows":         s.skippedRows.Load(),
		"breakers":             breakers,
	})
}
