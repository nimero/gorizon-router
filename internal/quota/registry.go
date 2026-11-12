package quota

import (
	"sync"
	"time"

	"gorizon-router/internal/domain"
)

// Snapshot is the current quota view of one provider key.
type Snapshot struct {
	Rule             domain.QuotaRule
	RequestsInWindow int64
	TokensInWindow   int64
	WindowResetsAt   time.Time
	Upstream         Observation
}

type event struct {
	at     time.Time
	tokens int64
}

type keyState struct {
	rule   domain.QuotaRule
	events []event
	obs    Observation
}

func (s *keyState) prune(now time.Time) {
	if !s.rule.Valid() {
		s.events = nil
		return
	}
	cutoff := now.Add(-s.rule.Window)
	i := 0
	for i < len(s.events) && !s.events[i].at.After(cutoff) {
		i++
	}
	s.events = s.events[i:]
}

// Registry holds the runtime quota state per provider key. It is safe for
// concurrent use; configuration comes from Sync, usage from Record, upstream
// readings from Observe or the poller.
type Registry struct {
	mu   sync.Mutex
	keys map[int64]*keyState
	now  func() time.Time
}

// NewRegistry returns an empty quota registry using now as its clock.
func NewRegistry(now func() time.Time) *Registry {
	return &Registry{keys: map[int64]*keyState{}, now: now}
}

// Sync replaces the configured quota rules. Runtime state of keys that
// still exist is kept: a config reload must not reset a rolling window.
func (r *Registry) Sync(keys []domain.ProviderKey) {
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()

	next := make(map[int64]*keyState, len(keys))
	for i := range keys {
		state := r.keys[keys[i].ID]
		if state == nil {
			state = &keyState{}
		}
		state.rule = keys[i].Quota
		state.prune(now)
		next[keys[i].ID] = state
	}
	r.keys = next
}

// Record counts one request and its tokens against the key's rolling window.
// Keys without a valid rule count nothing.
func (r *Registry) Record(keyID int64, tokens int64) {
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()

	state := r.keys[keyID]
	if state == nil || !state.rule.Valid() {
		return
	}
	state.prune(now)
	state.events = append(state.events, event{at: now, tokens: max(tokens, 0)})
}

// Observe stores the latest upstream reading for the key. Unknown keys are
// ignored, so a probe racing a config reload cannot resurrect a removed key.
func (r *Registry) Observe(keyID int64, obs Observation) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if state := r.keys[keyID]; state != nil {
		state.obs = obs
	}
}

// Snapshot returns the current view of one key.
func (r *Registry) Snapshot(keyID int64) (Snapshot, bool) {
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()

	state := r.keys[keyID]
	if state == nil {
		return Snapshot{}, false
	}
	state.prune(now)

	snap := Snapshot{
		Rule:             state.rule,
		RequestsInWindow: int64(len(state.events)),
		Upstream:         state.obs,
	}
	for _, e := range state.events {
		snap.TokensInWindow += e.tokens
	}
	if len(state.events) > 0 && state.rule.Valid() {
		snap.WindowResetsAt = state.events[0].at.Add(state.rule.Window)
	}
	return snap, true
}
