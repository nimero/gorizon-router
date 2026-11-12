// Package cache is the Gorizon hot path: /v1/models and client key
// validation read exclusively from here and never fall through to SQLite.
//
// The state is an immutable Snapshot behind an atomic pointer. A reader
// loads one pointer and then works on a copy-free view; a writer builds a
// fresh snapshot and swaps it in. With that single-writer discipline the
// hot path is race-free by construction, which -race verifies.
package cache

import (
	"slices"
	"sync/atomic"

	"gorizon-router/internal/domain"
)

// Snapshot is an immutable view of the hot state. Construct one with
// NewSnapshot and publish it with Cache.Replace.
type Snapshot struct {
	models []domain.Model

	clientKeys   map[string]domain.ClientKey    // by sha256 hash
	providerKeys map[int64][]domain.ProviderKey // by provider id
	providers    map[int64]domain.Provider      // by provider id
}

// NewSnapshot builds a snapshot from flat slices. Inputs are copied, so
// later mutations by the caller cannot corrupt the published state.
func NewSnapshot(models []domain.Model, clientKeys []domain.ClientKey, providerKeys []domain.ProviderKey, providers []domain.Provider) *Snapshot {
	s := &Snapshot{
		models:       slices.Clone(models),
		clientKeys:   make(map[string]domain.ClientKey, len(clientKeys)),
		providerKeys: make(map[int64][]domain.ProviderKey),
		providers:    make(map[int64]domain.Provider, len(providers)),
	}
	for _, key := range clientKeys {
		s.clientKeys[key.KeyHash] = key
	}
	for _, key := range providerKeys {
		s.providerKeys[key.ProviderID] = append(s.providerKeys[key.ProviderID], key)
	}
	for _, p := range providers {
		s.providers[p.ID] = p
	}
	slices.SortFunc(s.models, func(a, b domain.Model) int {
		if c := compareStrings(a.PublicID(), b.PublicID()); c != 0 {
			return c
		}
		return compareInt64(a.ID, b.ID)
	})
	return s
}

func compareStrings(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func compareInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

// Cache publishes snapshots. Replace is the only write; every read is a
// pointer load, so the hot path never blocks and never allocates a lock.
type Cache struct {
	snap atomic.Pointer[Snapshot]
}

// New returns a cache serving an empty snapshot.
func New() *Cache {
	c := &Cache{}
	c.Replace(NewSnapshot(nil, nil, nil, nil))
	return c
}

// Replace atomically swaps the hot state. It is safe to call from any
// goroutine; the intended pattern is a single publisher (startup load,
// sync worker) calling it repeatedly.
func (c *Cache) Replace(s *Snapshot) {
	c.snap.Store(s)
}

// ListModels returns every enabled model, sorted by public ID so handlers
// emit a stable list without sorting per request.
func (c *Cache) ListModels() []domain.Model {
	return c.snap.Load().models
}

// ClientKey resolves a client key by the sha256 hash of the presented
// sk-grzn-... key.
func (c *Cache) ClientKey(keyHash string) (domain.ClientKey, bool) {
	key, ok := c.snap.Load().clientKeys[keyHash]
	return key, ok
}

// ModelsForClient returns the models a client key may call, by the key's
// sha256 hash. An unknown hash yields no models and ok=false, which the
// handler reports as an authentication failure.
func (c *Cache) ModelsForClient(keyHash string) ([]domain.Model, bool) {
	key, ok := c.ClientKey(keyHash)
	if !ok {
		return nil, false
	}
	var models []domain.Model
	for _, m := range c.ListModels() {
		if key.AllowsModel(m.PublicID()) {
			models = append(models, m)
		}
	}
	return models, true
}

// ProviderKeys returns the upstream keys of one provider, snapshot order.
func (c *Cache) ProviderKeys(providerID int64) []domain.ProviderKey {
	return c.snap.Load().providerKeys[providerID]
}

// Provider returns one enabled provider by ID.
func (c *Cache) Provider(id int64) (domain.Provider, bool) {
	p, ok := c.snap.Load().providers[id]
	return p, ok
}
