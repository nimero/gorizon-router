package router

import (
	"net/http"
	"net/url"
	"strings"

	"gorizon-router/internal/store"
)

func (s *Server) adminDB(w http.ResponseWriter, r *http.Request) bool {
	if !s.requireAdmin(w, r) {
		return false
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if !sameOriginAdminRequest(r) {
			writeError(w, http.StatusForbidden, "cross_origin_admin_request", "cross-origin admin requests are not allowed")
			return false
		}
		if r.ContentLength != 0 && !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
			writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "admin mutations require application/json")
			return false
		}
	}
	if s.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unavailable", "database is not configured")
		return false
	}
	return true
}

// sameOriginAdminRequest rejects a browser mutation whose Origin names another
// scheme or host. Requests without Origin (CLI, legacy bearer) are allowed.
func sameOriginAdminRequest(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" {
		return false
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return parsed.Scheme == scheme && parsed.Host == r.Host
}

func (s *Server) handleAdminProviders(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	providers, err := store.ListProviders(r.Context(), s.db)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "providers_unavailable", "could not read providers")
		return
	}
	s.applyKeyRuntime(providers)
	writeJSON(w, http.StatusOK, map[string]any{"data": providers})
}

func (s *Server) applyKeyRuntime(providers []store.ProviderAdmin) {
	if s.keys == nil {
		return
	}
	for i := range providers {
		for j := range providers[i].Keys {
			key := &providers[i].Keys[j]
			live, ok := s.keys.State(providers[i].ID, key.ID)
			if !ok {
				continue
			}
			key.Status = string(live.Status)
			if live.CooldownUntil.IsZero() {
				key.CooldownUntil = nil
			} else {
				at := live.CooldownUntil
				key.CooldownUntil = &at
			}
		}
	}
}

func (s *Server) handleAdminClientKeys(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	keys, err := store.ListClientKeys(r.Context(), s.db)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "client_keys_unavailable", "could not read client keys")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": keys})
}

func (s *Server) handleAdminCombos(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": s.cache.ListCombos()})
}

func (s *Server) handleAdminProxies(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	pools, err := store.ListProxyPools(r.Context(), s.db)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "proxies_unavailable", "could not read proxy pools")
		return
	}
	s.applyProxyRuntime(pools)
	writeJSON(w, http.StatusOK, map[string]any{"data": pools})
}

func (s *Server) applyProxyRuntime(pools []store.ProxyPoolAdmin) {
	for i := range pools {
		for j := range pools[i].Proxies {
			proxy := &pools[i].Proxies[j]
			proxy.URL = redactProxyURL(proxy.URL)
			if s.proxies == nil {
				continue
			}
			if health, ok := s.proxies.ProxyStatus(proxy.ID); ok {
				proxy.Alive = health.Alive
				proxy.LatencyMs = 0
				if health.Alive {
					proxy.LatencyMs = health.Latency.Milliseconds()
				}
			}
		}
	}
}

func redactProxyURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "[invalid URL]"
	}
	if parsed.User == nil {
		return raw
	}
	parsed.User = url.User("redacted")
	return parsed.String()
}

func (s *Server) handleAdminSettings(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	settings, err := store.ListSettings(r.Context(), s.db)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "settings_unavailable", "could not read settings")
		return
	}
	for i := range settings {
		if sensitiveSetting(settings[i].Key) {
			settings[i].Value = "[redacted]"
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": settings})
}

func sensitiveSetting(key string) bool {
	lower := strings.ToLower(key)
	for _, marker := range []string{"secret", "password", "token", "api_key"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}
