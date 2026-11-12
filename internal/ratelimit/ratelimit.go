// Package ratelimit enforces per-client-key limits with sliding windows.
package ratelimit

import (
	"sync"
	"time"

	"gorizon-router/internal/domain"
)

const windowSpan = time.Minute

type tokenEvent struct {
	at     time.Time
	tokens int64
}

type guard struct {
	rpmLimit int64
	tpmLimit int64
	requests []time.Time
	tokens   []tokenEvent
}

// Registry is the in-memory limiter state per client key.
type Registry struct {
	mu     sync.Mutex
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
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()

	next := make(map[int64]*guard, len(keys))
	for _, key := range keys {
		g := r.guards[key.ID]
		if g == nil {
			g = &guard{}
		}
		g.rpmLimit = key.RPMLimit
		g.tpmLimit = key.TPMLimit
		g.prune(now)
		next[key.ID] = g
	}
	r.guards = next
}

// Allow reports whether a request may proceed and counts it when allowed.
// A zero limit means unlimited; a rejected request is not counted.
func (r *Registry) Allow(key domain.ClientKey) bool {
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()

	g := r.guards[key.ID]
	if g == nil {
		g = &guard{rpmLimit: key.RPMLimit, tpmLimit: key.TPMLimit}
		r.guards[key.ID] = g
	}
	g.prune(now)

	if g.rpmLimit > 0 && int64(len(g.requests)) >= g.rpmLimit {
		return false
	}
	if g.tpmLimit > 0 && g.tokenSum() >= g.tpmLimit {
		return false
	}
	g.requests = append(g.requests, now)
	return true
}

// RecordTokens counts tokens against the key's minute.
func (r *Registry) RecordTokens(keyID, tokens int64) {
	if tokens <= 0 {
		return
	}
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()

	g := r.guards[keyID]
	if g == nil {
		return
	}
	g.prune(now)
	g.tokens = append(g.tokens, tokenEvent{at: now, tokens: tokens})
}

func (g *guard) prune(now time.Time) {
	cutoff := now.Add(-windowSpan)
	requests := g.requests[:0]
	for _, at := range g.requests {
		if at.After(cutoff) {
			requests = append(requests, at)
		}
	}
	g.requests = requests

	tokens := g.tokens[:0]
	for _, e := range g.tokens {
		if e.at.After(cutoff) {
			tokens = append(tokens, e)
		}
	}
	g.tokens = tokens
}

func (g *guard) tokenSum() int64 {
	var sum int64
	for _, e := range g.tokens {
		sum += e.tokens
	}
	return sum
}
