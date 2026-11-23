package router

import (
	"crypto/subtle"
	"net"
	"net/http"
	"strings"

	"gorizon-router/internal/breaker"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/metrics"
)

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if !s.metricsAuthorized(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	runtime := metrics.Runtime{Started: s.started}
	providers := s.cache.ListProviders()
	runtime.Providers = make([]metrics.ProviderState, 0, len(providers))
	statuses := []domain.KeyStatus{domain.KeyActive, domain.KeyCooldown, domain.KeyExhausted, domain.KeyDisabled}
	for _, provider := range providers {
		breakerState := 0
		if s.breaker != nil {
			switch s.breaker.Snapshot(provider.ID).State {
			case breaker.StateHalfOpen:
				breakerState = 1
			case breaker.StateOpen:
				breakerState = 2
			}
		}
		runtime.Providers = append(runtime.Providers, metrics.ProviderState{ID: provider.ID, Breaker: breakerState})

		counts := map[domain.KeyStatus]int{}
		for _, key := range s.cache.ProviderKeys(provider.ID) {
			status := key.Status
			if s.keys != nil {
				if live, ok := s.keys.State(provider.ID, key.ID); ok {
					status = live.Status
				}
			}
			counts[status]++
		}
		for _, status := range statuses {
			runtime.Keys = append(runtime.Keys, metrics.KeyState{
				ProviderID: provider.ID,
				Status:     string(status),
				Count:      counts[status],
			})
		}
	}
	if s.logs != nil {
		runtime.RequestLogDropped = s.logs.Dropped()
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if err := s.metrics.Render(w, runtime); err != nil {
		http.Error(w, "metrics unavailable", http.StatusInternalServerError)
	}
}

// metricsAuthorized requires a bearer token when configured. Without a token
// only loopback scrapes are accepted, never a forwarded client address.
func (s *Server) metricsAuthorized(r *http.Request) bool {
	if s.metricsToken != "" {
		header := r.Header.Get("Authorization")
		const prefix = "Bearer "
		if !strings.HasPrefix(header, prefix) {
			return false
		}
		return subtle.ConstantTimeCompare([]byte(strings.TrimPrefix(header, prefix)), []byte(s.metricsToken)) == 1
	}
	host := r.RemoteAddr
	if parsed, _, err := net.SplitHostPort(host); err == nil {
		host = parsed
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
