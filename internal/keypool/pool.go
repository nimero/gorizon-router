// Package keypool rotates a provider's upstream keys and rests rate-limited
// ones. Runtime state lives here, not in the config snapshot.
package keypool

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"gorizon-router/internal/domain"
)

var (
	// ErrNoKeyAvailable means every key of the provider is cooling down or dead.
	ErrNoKeyAvailable = errors.New("keypool: no key available")
	// ErrUnknownProvider means the registry has no pool for the provider.
	ErrUnknownProvider = errors.New("keypool: unknown provider")
)

type slot struct {
	key         domain.ProviderKey
	uses        int64
	lastUsed    time.Time
	current     int      // smooth weighted round-robin score
	fingerprint [32]byte // detects a replaced secret across reloads
}

// Pool holds the runtime state of one provider's keys. A single mutex guards
// it: a selection is a few comparisons, so the lock is cheaper than copying.
type Pool struct {
	mu       sync.Mutex
	strategy domain.RotationStrategy
	slots    []slot // ordered by key ID; failover treats the lowest ID as primary
	now      func() time.Time
}

// New builds a pool with every key active, as its configuration says.
func New(strategy domain.RotationStrategy, keys []domain.ProviderKey, now func() time.Time) *Pool {
	p := &Pool{strategy: strategy, now: now}
	for _, k := range keys {
		p.slots = append(p.slots, slot{
			key:         k,
			lastUsed:    k.LastUsedAt,
			fingerprint: sha256.Sum256([]byte(k.APIKey.Reveal())),
		})
	}
	slices.SortFunc(p.slots, func(a, b slot) int { return cmp.Compare(a.key.ID, b.key.ID) })
	return p
}

// Acquire picks the next available key by the pool's strategy and counts the
// use. It returns a copy, so callers cannot change the pool's state.
func (p *Pool) Acquire() (domain.ProviderKey, error) {
	return p.AcquireWhere(nil)
}

// AcquireWhere is Acquire with an extra predicate, used to skip keys whose
// local quota window is exhausted.
func (p *Pool) AcquireWhere(allow func(domain.ProviderKey) bool) (domain.ProviderKey, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := p.now()
	ready := make([]*slot, 0, len(p.slots))
	for i := range p.slots {
		s := &p.slots[i]
		s.key.Thaw(now)
		if s.key.Available(now) && (allow == nil || allow(s.key)) {
			ready = append(ready, s)
		}
	}
	if len(ready) == 0 {
		return domain.ProviderKey{}, ErrNoKeyAvailable
	}

	chosen := p.choose(ready)
	chosen.uses++
	chosen.lastUsed = now
	return chosen.key, nil
}

func (p *Pool) choose(ready []*slot) *slot {
	switch p.strategy {
	case domain.RotationLeastUsed:
		best := ready[0]
		for _, s := range ready[1:] {
			if s.uses < best.uses {
				best = s
			}
		}
		return best
	case domain.RotationFailover:
		return ready[0]
	default:
		return smoothWeighted(ready)
	}
}

// smoothWeighted is smooth weighted round-robin: add weights, pick the
// highest, subtract the total. Equal weights reduce to plain round-robin.
func smoothWeighted(ready []*slot) *slot {
	total := 0
	var best *slot
	for _, s := range ready {
		s.current += s.key.Weight
		total += s.key.Weight
		if best == nil || s.current > best.current {
			best = s
		}
	}
	best.current -= total
	return best
}

// Report applies an upstream response: 429 rests the key, 401 and 402 kill it,
// anything else changes nothing.
func (p *Pool) Report(keyID int64, status int, h http.Header) {
	p.mu.Lock()
	defer p.mu.Unlock()

	s := p.find(keyID)
	if s == nil {
		return
	}
	now := p.now()
	switch status {
	case http.StatusTooManyRequests:
		s.key.Limit(now.Add(cooldownFor(h, now)))
	case http.StatusUnauthorized, http.StatusPaymentRequired:
		s.key.Kill()
	}
}

func (p *Pool) Note(keyID int64, result string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s := p.find(keyID); s != nil {
		s.key.LastResult, s.key.LastResultAt = result, p.now()
	}
}

func (p *Pool) find(keyID int64) *slot {
	for i := range p.slots {
		if p.slots[i].key.ID == keyID {
			return &p.slots[i]
		}
	}
	return nil
}

// RetryAfter reports the nearest moment a cooldown key becomes usable.
func (p *Pool) RetryAfter() (time.Duration, bool) {
	return p.RetryAfterWhere(nil)
}

// RetryAfterWhere reports the nearest cooldown among keys that satisfy allow.
// An available key that fails allow does not hide a real cooldown behind it.
func (p *Pool) RetryAfterWhere(allow func(domain.ProviderKey) bool) (time.Duration, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	var soonest time.Time
	for i := range p.slots {
		s := &p.slots[i]
		s.key.Thaw(now)
		allowed := allow == nil || allow(s.key)
		if s.key.Available(now) {
			if allowed {
				return 0, true
			}
			continue
		}
		if allowed && s.key.Status == domain.KeyCooldown && (soonest.IsZero() || s.key.CooldownUntil.Before(soonest)) {
			soonest = s.key.CooldownUntil
		}
	}
	if soonest.IsZero() {
		return 0, false
	}
	return soonest.Sub(now), true
}

// Key returns a snapshot of one key's current state.
func (p *Pool) Key(keyID int64) (domain.ProviderKey, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.find(keyID)
	if s == nil {
		return domain.ProviderKey{}, false
	}
	return s.key, true
}

// State returns a snapshot with an expired cooldown already thawed.
func (p *Pool) State(keyID int64) (domain.ProviderKey, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.find(keyID)
	if s == nil {
		return domain.ProviderKey{}, false
	}
	s.key.Thaw(p.now())
	return s.key, true
}

// SetStatus replaces one key's lifecycle state for an admin action.
func (p *Pool) SetStatus(keyID int64, status domain.KeyStatus, cooldownUntil time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.find(keyID)
	if s == nil {
		return false
	}
	s.key.Status = status
	s.key.CooldownUntil = cooldownUntil
	return true
}

// KeySnapshot is the persisted view of one key's runtime state.
type KeySnapshot struct {
	Key        domain.ProviderKey
	Uses       int64
	LastUsedAt time.Time
}

// Snapshots returns every key with expired cooldowns already thawed.
func (p *Pool) Snapshots() []KeySnapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	out := make([]KeySnapshot, 0, len(p.slots))
	for i := range p.slots {
		p.slots[i].key.Thaw(now)
		out = append(out, KeySnapshot{
			Key:        p.slots[i].key,
			Uses:       p.slots[i].uses,
			LastUsedAt: p.slots[i].lastUsed,
		})
	}
	return out
}

// inherit carries cooldowns, kills and use counts across a config reload. A
// disabled key stays disabled: that is an admin action.
func (p *Pool) inherit(prev *Pool) {
	prev.mu.Lock()
	defer prev.mu.Unlock()

	for i := range p.slots {
		s := &p.slots[i]
		old := prev.find(s.key.ID)
		if old == nil {
			continue
		}
		if s.fingerprint != old.fingerprint {
			// A new secret is a new identity: never inherit a kill or cooldown
			// that belongs to the old credential.
			continue
		}
		s.uses, s.current, s.lastUsed = old.uses, old.current, old.lastUsed
		s.key.LastResult, s.key.LastResultAt = old.key.LastResult, old.key.LastResultAt
		if s.key.Status == domain.KeyDisabled || old.key.Status == domain.KeyDisabled {
			continue
		}
		s.key.Status = old.key.Status
		s.key.CooldownUntil = old.key.CooldownUntil
	}
}
