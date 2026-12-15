package keypool

import (
	"net/http"
	"sync"
	"time"

	"gorizon-router/internal/domain"
)

// Registry holds one Pool per provider. Sync rebuilds the pools from
// configuration and keeps the runtime state of keys that still exist.
type Registry struct {
	mu    sync.RWMutex
	pools map[int64]*Pool
	now   func() time.Time
}

// NewRegistry returns an empty registry.
func NewRegistry(now func() time.Time) *Registry {
	return &Registry{pools: map[int64]*Pool{}, now: now}
}

// Sync replaces the configuration. Keys dropped from it leave the rotation.
func (r *Registry) Sync(providers []domain.Provider, keys []domain.ProviderKey) {
	byProvider := make(map[int64][]domain.ProviderKey)
	for _, k := range keys {
		byProvider[k.ProviderID] = append(byProvider[k.ProviderID], k)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	pools := make(map[int64]*Pool, len(providers))
	for _, prov := range providers {
		pool := New(prov.KeyRotation, byProvider[prov.ID], r.now)
		if prev := r.pools[prov.ID]; prev != nil {
			pool.inherit(prev)
		}
		pools[prov.ID] = pool
	}
	r.pools = pools
}

func (r *Registry) Acquire(providerID int64) (domain.ProviderKey, error) {
	return r.AcquireWhere(providerID, nil)
}

// AcquireWhere picks a key that also satisfies allow.
func (r *Registry) AcquireWhere(providerID int64, allow func(domain.ProviderKey) bool) (domain.ProviderKey, error) {
	pool := r.pool(providerID)
	if pool == nil {
		return domain.ProviderKey{}, ErrUnknownProvider
	}
	return pool.AcquireWhere(allow)
}

// RetryAfter reports the nearest cooldown end across one provider's keys.
func (r *Registry) RetryAfter(providerID int64) (time.Duration, bool) {
	return r.RetryAfterWhere(providerID, nil)
}

// RetryAfterWhere reports the nearest cooldown printed by keys that satisfy allow.
func (r *Registry) RetryAfterWhere(providerID int64, allow func(domain.ProviderKey) bool) (time.Duration, bool) {
	pool := r.pool(providerID)
	if pool == nil {
		return 0, false
	}
	return pool.RetryAfterWhere(allow)
}

// Report applies an upstream response to the key that served it.
func (r *Registry) Report(providerID, keyID int64, status int, h http.Header) {
	if pool := r.pool(providerID); pool != nil {
		pool.Report(keyID, status, h)
	}
}

func (r *Registry) Note(providerID, keyID int64, result string) {
	if pool := r.pool(providerID); pool != nil {
		pool.Note(keyID, result)
	}
}

func (r *Registry) pool(providerID int64) *Pool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.pools[providerID]
}

func (r *Registry) Key(providerID, keyID int64) (domain.ProviderKey, bool) {
	pool := r.pool(providerID)
	if pool == nil {
		return domain.ProviderKey{}, false
	}
	return pool.Key(keyID)
}

// State returns one key's state with an expired cooldown already thawed.
func (r *Registry) State(providerID, keyID int64) (domain.ProviderKey, bool) {
	pool := r.pool(providerID)
	if pool == nil {
		return domain.ProviderKey{}, false
	}
	return pool.State(keyID)
}

// SetStatus applies an admin status change to the live pool.
func (r *Registry) SetStatus(providerID, keyID int64, status domain.KeyStatus, cooldownUntil time.Time) bool {
	pool := r.pool(providerID)
	if pool == nil {
		return false
	}
	return pool.SetStatus(keyID, status, cooldownUntil)
}

// Snapshots returns every live key for the runtime-state writer.
func (r *Registry) Snapshots() []KeySnapshot {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []KeySnapshot
	for _, pool := range r.pools {
		out = append(out, pool.Snapshots()...)
	}
	return out
}
