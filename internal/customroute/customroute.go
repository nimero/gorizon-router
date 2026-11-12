// Package customroute maps user-registered path prefixes to providers.
package customroute

import (
	"sort"
	"strings"
	"sync"
)

// Route sends everything under Prefix to one provider.
type Route struct {
	Prefix     string `json:"prefix"`
	ProviderID int64  `json:"provider_id"`
}

// Registry holds the configured routes, longest prefix first.
type Registry struct {
	mu     sync.RWMutex
	routes []Route
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry { return &Registry{} }

// Sync replaces the configuration.
func (r *Registry) Sync(routes []Route) {
	sorted := append([]Route(nil), routes...)
	sort.SliceStable(sorted, func(i, j int) bool { return len(sorted[i].Prefix) > len(sorted[j].Prefix) })

	r.mu.Lock()
	defer r.mu.Unlock()
	r.routes = sorted
}

// Match returns the longest route covering path and the suffix after its
// prefix. A suffix always starts with "/" or is empty.
func (r *Registry) Match(path string) (Route, string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, route := range r.routes {
		if path == route.Prefix {
			return route, "", true
		}
		if strings.HasPrefix(path, route.Prefix+"/") {
			return route, strings.TrimPrefix(path, route.Prefix), true
		}
	}
	return Route{}, "", false
}
