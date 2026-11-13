package quota

import (
	"cmp"
	"slices"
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

// KeySnapshot is one key tagged for the runtime-state writer.
type KeySnapshot struct {
	KeyID    int64
	Snapshot Snapshot
}

type event struct {
	at     time.Time
	tokens int64
}

type keyState struct {
	rule           domain.QuotaRule
	events         []event
	seededRequests int64
	seededTokens   int64
	seededUntil    time.Time
	obs            Observation
}

func (s *keyState) prune(now time.Time) {
	if !s.seededUntil.IsZero() && !s.seededUntil.After(now) {
		s.seededRequests = 0
		s.seededTokens = 0
		s.seededUntil = time.Time{}
	}
	if !s.rule.Valid() {
		s.events = nil
		s.seededRequests = 0
		s.seededTokens = 0
		s.seededUntil = time.Time{}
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
	return snapshotLocked(state, now), true
}

func snapshotLocked(state *keyState, now time.Time) Snapshot {
	state.prune(now)
	snap := Snapshot{
		Rule:             state.rule,
		RequestsInWindow: state.seededRequests + int64(len(state.events)),
		Upstream:         state.obs,
	}
	for _, event := range state.events {
		snap.TokensInWindow += event.tokens
	}
	snap.TokensInWindow += state.seededTokens
	if !state.seededUntil.IsZero() {
		snap.WindowResetsAt = state.seededUntil
	}
	if len(state.events) > 0 && state.rule.Valid() {
		eventReset := state.events[0].at.Add(state.rule.Window)
		if snap.WindowResetsAt.IsZero() || eventReset.Before(snap.WindowResetsAt) {
			snap.WindowResetsAt = eventReset
		}
	}
	return snap
}

// Snapshots returns every key for the runtime-state writer, sorted by key id.
func (r *Registry) Snapshots() []KeySnapshot {
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()

	out := make([]KeySnapshot, 0, len(r.keys))
	for keyID, state := range r.keys {
		out = append(out, KeySnapshot{KeyID: keyID, Snapshot: snapshotLocked(state, now)})
	}
	slices.SortFunc(out, func(a, b KeySnapshot) int { return cmp.Compare(a.KeyID, b.KeyID) })
	return out
}

// Restore seeds summarized rolling-window totals saved before a restart.
// It is called once after Sync, before the first Record.
func (r *Registry) Restore(states map[int64]Snapshot) {
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()

	for keyID, saved := range states {
		state := r.keys[keyID]
		if state == nil {
			continue
		}
		state.obs = saved.Upstream
		if !saved.WindowResetsAt.IsZero() && saved.WindowResetsAt.After(now) {
			state.seededRequests = saved.RequestsInWindow
			state.seededTokens = saved.TokensInWindow
			state.seededUntil = saved.WindowResetsAt
		}
	}
}
