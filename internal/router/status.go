package router

import (
	"log/slog"
	"net/http"
	"runtime"
	"sort"
	"time"

	"gorizon-router/internal/buildinfo"
	"gorizon-router/internal/currency"
	"gorizon-router/internal/procmem"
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

	memory, resident := procmem.Resident()
	if !resident {
		memory = mem.Sys - mem.HeapReleased
	}
	var cacheEntries, cacheBytes int64
	if s.responses != nil {
		entries, size, err := s.responses.Usage(r.Context())
		if err != nil {
			slog.Warn("admin: response cache usage failed", "error", err)
		} else {
			cacheEntries, cacheBytes = entries, size
		}
	}

	currencyCode := ""
	s.moneyMu.RLock()
	money := s.money
	if money != nil {
		currencyCode = money.Base()
	}
	s.moneyMu.RUnlock()
	currenciesWithoutRate := s.currenciesWithoutRate(money)
	syncAt, syncKnown := s.currencySyncTime(r)
	// A configured source that never synced has no rates at all; reporting it
	// as fresh would hide a broken sync from the dashboard.
	sourceConfigured := s.currencySync != nil && s.currencySync.Configured(r.Context())
	stale := (!syncKnown && sourceConfigured) || (syncKnown && s.now().Sub(syncAt) > 72*time.Hour)
	var syncAtValue any
	if syncKnown {
		syncAtValue = syncAt.Format(time.RFC3339)
	}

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
		"version":                 buildinfo.Version,
		"uptime_seconds":          int64(time.Since(s.started).Seconds()),
		"rss_bytes":               memory,
		"memory_resident":         resident,
		"cache_entries":           cacheEntries,
		"cache_bytes":             cacheBytes,
		"goroutines":              runtime.NumGoroutine(),
		"models":                  len(s.cache.ListModels()),
		"combos":                  len(s.cache.ListCombos()),
		"proxies_alive":           alive,
		"proxies_total":           total,
		"requests_24h":            stats.Requests24h,
		"rpm":                     stats.RPM,
		"cost_24h":                stats.Cost24h,
		"saved_cost_24h":          stats.SavedCost24h,
		"cache_hit_rate":          cacheHitRate,
		"avg_ttft_ms":             stats.AvgTTFTms,
		"active_client_keys":      stats.ActiveClientKeys,
		"active_provider_keys":    stats.ActiveProviderKeys,
		"currency":                currencyCode,
		"currencies_without_rate": currenciesWithoutRate,
		"currency_sync_at":        syncAtValue,
		"currency_stale":          stale,
		"skipped_rows":            s.skippedRows.Load(),
		"breakers":                breakers,
	})
}

func (s *Server) currenciesWithoutRate(money *currency.Converter) []string {
	if money == nil {
		return nil
	}
	seen := map[string]bool{}
	add := func(code string) {
		if code == "" || code == money.Base() {
			return
		}
		if _, ok := money.Rate(code); !ok {
			seen[code] = true
		}
	}
	for _, model := range s.cache.ListModels() {
		add(model.Currency)
	}
	for _, provider := range s.cache.ListProviders() {
		add(provider.PriceCurrency)
	}
	codes := make([]string, 0, len(seen))
	for code := range seen {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes
}
