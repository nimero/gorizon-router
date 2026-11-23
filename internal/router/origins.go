package router

import (
	"net/http"
	"net/url"
	"strings"

	"gorizon-router/internal/clientip"
)

// normalizeOrigins turns configured values into lower-case scheme://host
// keys. Invalid entries are ignored: a typo must not lock the admin out.
func normalizeOrigins(raw []string) []string {
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parsed, err := url.Parse(item)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			continue
		}
		out = append(out, strings.ToLower(parsed.Scheme)+"://"+strings.ToLower(parsed.Host))
	}
	return out
}

// adminOriginAllowed accepts same-host admin requests and any origin listed in
// GORIZON_TRUSTED_ORIGINS. Requests without Origin are CLI clients and pass.
func (s *Server) adminOriginAllowed(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" {
		return false
	}
	key := strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host)
	for _, allowed := range s.trustedOrigin {
		if allowed == key {
			return true
		}
	}

	hosts := []string{r.Host}
	// A reverse proxy may rewrite Host; trust its forwarded host only when the
	// direct peer is a configured proxy.
	if s.clientIP != nil && s.clientIP.Trusted(clientip.From(r.Context())) {
		if forwarded := r.Header.Get("X-Forwarded-Host"); forwarded != "" {
			hosts = append(hosts, strings.TrimSpace(strings.Split(forwarded, ",")[0]))
		}
	}
	for _, host := range hosts {
		// The scheme is not compared: TLS may terminate at the proxy, where the
		// browser sends https while this hop is plain http.
		if host != "" && strings.EqualFold(parsed.Host, host) {
			return true
		}
	}
	return false
}

// corsOrigin reports whether a browser origin may call the client API. An empty
// list keeps the documented "*" default.
func (s *Server) corsOrigin(origin string) (allowed, wildcard bool) {
	if len(s.corsOrigins) == 0 {
		return true, true
	}
	parsed, err := url.Parse(strings.TrimSpace(origin))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return false, false
	}
	key := strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host)
	for _, configured := range s.corsOrigins {
		if configured == key || configured == "*" {
			return true, configured == "*"
		}
	}
	return false, false
}

// corsMiddleware handles preflight and adds CORS headers to the client API.
// Admin routes are excluded: the admin UI is served from the same origin.
func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !clientAPIPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin == "" {
			next.ServeHTTP(w, r)
			return
		}
		allowed, wildcard := s.corsOrigin(origin)
		preflight := r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != ""
		if preflight {
			if !allowed {
				writeError(w, http.StatusForbidden, "cors_origin_not_allowed", "origin is not allowed")
				return
			}
			setCORSHeaders(w, origin, wildcard)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Gorizon-Cache, X-Gorizon-Upstream, X-Request-Id, x-api-key, anthropic-version, anthropic-beta")
			w.Header().Set("Access-Control-Max-Age", "86400")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if allowed {
			setCORSHeaders(w, origin, wildcard)
		}
		next.ServeHTTP(w, r)
	})
}

func setCORSHeaders(w http.ResponseWriter, origin string, wildcard bool) {
	w.Header().Add("Access-Control-Expose-Headers", "X-Gorizon-Provider, X-Gorizon-Key-Id, X-Gorizon-Attempts, X-Gorizon-Cache, X-Gorizon-Cost, X-Request-Id")
	if wildcard {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Add("Vary", "Origin")
}

func clientAPIPath(path string) bool {
	return strings.HasPrefix(path, "/v1/") || strings.HasPrefix(path, "/custom/")
}
