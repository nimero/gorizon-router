// Package ratelimit enforces per-client-key limits with ring counters: one
// second buckets for RPM and TPM, one minute buckets for RPD.
package ratelimit

import (
	"sync"
	"time"

	"gorizon-router/internal/domain"
)

const (
	rpmBuckets = 60
	rpdBuckets = 1440
	tpmBuckets = 60
)

// ring is a fixed window of buckets with a running total. A bucket is reused
// when its absolute index comes around again, and the total only walks
// forward, so a request costs O(1) once the ring is warm.
type ring struct {
	values      []int64
	indexes     []int64
	total       int64
	cursor      int64
	initialized bool
}

func newRing(size int) ring {
	return ring{values: make([]int64, size), indexes: make([]int64, size)}
}

func (r *ring) advance(index int64) {
	if !r.initialized {
		r.cursor, r.initialized = index, true
		return
	}
	if index <= r.cursor {
		return
	}
	if index-r.cursor >= int64(len(r.values)) {
		for i := range r.values {
			r.values[i], r.indexes[i] = 0, 0
		}
		r.total, r.cursor = 0, index
		return
	}
	for r.cursor < index {
		r.cursor++
		pos := int(r.cursor % int64(len(r.values)))
		if r.indexes[pos] == r.cursor {
			r.total -= r.values[pos]
			r.values[pos] = 0
		}
	}
}

func (r *ring) add(index, value int64) {
	pos := int(index % int64(len(r.values)))
	if r.indexes[pos] != index {
		r.total -= r.values[pos]
		r.values[pos], r.indexes[pos] = 0, index
	}
	r.values[pos] += value
	r.total += value
}

type guard struct {
	mu       sync.Mutex
	rpmLimit int64
	rpdLimit int64
	tpmLimit int64
	rpm      ring
	rpd      ring
	tpm      ring
}

func newGuard(key domain.ClientKey) *guard {
	return &guard{
		rpmLimit: key.RPMLimit,
		rpdLimit: key.RPDLimit,
		tpmLimit: key.TPMLimit,
		rpm:      newRing(rpmBuckets),
		rpd:      newRing(rpdBuckets),
		tpm:      newRing(tpmBuckets),
	}
}

// Registry is the in-memory limiter state per client key.
type Registry struct {
	mu     sync.RWMutex
	guards map[int64]*guard
	now    func() time.Time
}

// NewRegistry returns an empty registry.
func NewRegistry(now func() time.Time) *Registry {
	if now == nil {
		now = time.Now
	}
	return &Registry{guards: map[int64]*guard{}, now: now}
}

// Sync updates limits from configuration, keeping window counters for keys
// that still exist. A change of limits must not reset current usage.
func (r *Registry) Sync(keys []domain.ClientKey) {
	r.mu.Lock()
	defer r.mu.Unlock()

	next := make(map[int64]*guard, len(keys))
	for _, key := range keys {
		g := r.guards[key.ID]
		if g == nil {
			g = newGuard(key)
		}
		g.mu.Lock()
		g.rpmLimit = key.RPMLimit
		g.rpdLimit = key.RPDLimit
		g.tpmLimit = key.TPMLimit
		g.mu.Unlock()
		next[key.ID] = g
	}
	r.guards = next
}

// Allow reports whether a request may proceed and counts it when allowed.
// A zero limit means unlimited; a rejected request is not counted.
func (r *Registry) Allow(key domain.ClientKey) bool {
	g := r.guard(key)
	g.mu.Lock()
	defer g.mu.Unlock()

	now := r.now()
	second := now.Unix()
	minute := now.Unix() / 60

	if g.rpmLimit > 0 {
		g.rpm.advance(second)
		if g.rpm.total >= g.rpmLimit {
			return false
		}
	}
	if g.rpdLimit > 0 {
		g.rpd.advance(minute)
		if g.rpd.total >= g.rpdLimit {
			return false
		}
	}
	if g.tpmLimit > 0 {
		g.tpm.advance(second)
		if g.tpm.total >= g.tpmLimit {
			return false
		}
	}
	if g.rpmLimit > 0 {
		g.rpm.add(second, 1)
	}
	if g.rpdLimit > 0 {
		g.rpd.add(minute, 1)
	}
	return true
}

// RecordTokens counts tokens against the key's minute when a TPM limit exists.
func (r *Registry) RecordTokens(keyID, tokens int64) {
	if tokens <= 0 {
		return
	}
	r.mu.RLock()
	g := r.guards[keyID]
	r.mu.RUnlock()
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.tpmLimit <= 0 {
		return
	}
	second := r.now().Unix()
	g.tpm.advance(second)
	g.tpm.add(second, tokens)
}

func (r *Registry) guard(key domain.ClientKey) *guard {
	r.mu.RLock()
	g := r.guards[key.ID]
	r.mu.RUnlock()
	if g != nil {
		return g
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if g = r.guards[key.ID]; g == nil {
		g = newGuard(key)
		r.guards[key.ID] = g
	}
	return g
}
