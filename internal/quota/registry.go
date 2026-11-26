package quota

import (
	"cmp"
	"slices"
	"sync"
	"time"

	"gorizon-router/internal/domain"
)

// bucketsPerWindow keeps rolling-window state bounded: each key holds 120
// counters instead of one event per request.
const bucketsPerWindow = 120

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

// counterRing aggregates requests and tokens into fixed buckets covering the
// rule window. A bucket ages out when its absolute index leaves the ring.
type counterRing struct {
	window   time.Duration
	bucket   time.Duration
	requests []int64
	tokens   []int64
	indexes  []int64
	reqTotal int64
	tokTotal int64
	cursor   int64
	started  bool
}

func newCounterRing(window time.Duration) *counterRing {
	bucket := window / bucketsPerWindow
	if bucket <= 0 {
		bucket = time.Nanosecond
	}
	return &counterRing{
		window:   window,
		bucket:   bucket,
		requests: make([]int64, bucketsPerWindow),
		tokens:   make([]int64, bucketsPerWindow),
		indexes:  make([]int64, bucketsPerWindow),
	}
}

func (r *counterRing) index(now time.Time) int64 {
	return now.UnixNano() / int64(r.bucket)
}

func (r *counterRing) advance(index int64) {
	if !r.started {
		r.cursor, r.started = index, true
		return
	}
	if index <= r.cursor {
		return
	}
	if index-r.cursor >= bucketsPerWindow {
		for i := range r.indexes {
			r.requests[i], r.tokens[i], r.indexes[i] = 0, 0, 0
		}
		r.reqTotal, r.tokTotal, r.cursor = 0, 0, index
		return
	}
	for r.cursor < index {
		r.cursor++
		pos := int(r.cursor % bucketsPerWindow)
		if r.indexes[pos] != r.cursor {
			r.reqTotal -= r.requests[pos]
			r.tokTotal -= r.tokens[pos]
			r.requests[pos], r.tokens[pos], r.indexes[pos] = 0, 0, r.cursor
		}
	}
}

func (r *counterRing) add(now time.Time, tokens int64) {
	r.seed(now, 1, tokens)
}

func (r *counterRing) seed(now time.Time, requests, tokens int64) {
	index := r.index(now)
	r.advance(index)
	pos := int(index % bucketsPerWindow)
	if r.indexes[pos] != index {
		r.reqTotal -= r.requests[pos]
		r.tokTotal -= r.tokens[pos]
		r.requests[pos], r.tokens[pos], r.indexes[pos] = 0, 0, index
	}
	r.requests[pos] += requests
	r.tokens[pos] += tokens
	r.reqTotal += requests
	r.tokTotal += tokens
}

// resetAt returns when the oldest counted request leaves the window.
func (r *counterRing) resetAt() time.Time {
	oldest := int64(-1)
	for i, index := range r.indexes {
		if r.requests[i] == 0 {
			continue
		}
		if oldest < 0 || index < oldest {
			oldest = index
		}
	}
	if oldest < 0 {
		return time.Time{}
	}
	return time.Unix(0, oldest*int64(r.bucket)+int64(r.window))
}

type keyState struct {
	rule           domain.QuotaRule
	counter        *counterRing
	seededRequests int64
	seededTokens   int64
	seededUntil    time.Time
	obs            Observation
}

// ensure keeps the ring aligned with the current rule and drops seeded totals
// whose window has passed.
func (s *keyState) ensure(now time.Time) {
	if !s.seededUntil.IsZero() && !s.seededUntil.After(now) {
		s.seededRequests = 0
		s.seededTokens = 0
		s.seededUntil = time.Time{}
	}
	if !s.rule.Valid() {
		s.counter = nil
		s.seededRequests = 0
		s.seededTokens = 0
		s.seededUntil = time.Time{}
		return
	}
	if s.counter == nil || s.counter.window != s.rule.Window {
		requests, tokens := int64(0), int64(0)
		if s.counter != nil {
			requests, tokens = s.counter.reqTotal, s.counter.tokTotal
		}
		s.counter = newCounterRing(s.rule.Window)
		s.counter.seed(now, requests, tokens)
	}
	s.counter.advance(s.counter.index(now))
}

// Registry holds per-key quota state, safe for concurrent use. Sync
// configures, Record counts usage, Observe and the poller report upstream data.
type Registry struct {
	mu   sync.RWMutex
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
		state.ensure(now)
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
	state.ensure(now)
	state.counter.add(now, max(tokens, 0))
}

// Observe merges a reading without erasing a balance the poller fetched.
// Unknown keys are ignored, so a probe cannot resurrect a removed key.
func (r *Registry) Observe(keyID int64, obs Observation) {
	r.mu.Lock()
	defer r.mu.Unlock()

	state := r.keys[keyID]
	if state == nil {
		return
	}
	mergeObservation(&state.obs, obs)
}

func mergeObservation(dst *Observation, src Observation) {
	if src.RemainingRequests != nil {
		dst.RemainingRequests = src.RemainingRequests
	}
	if src.RemainingTokens != nil {
		dst.RemainingTokens = src.RemainingTokens
	}
	if src.LimitRequests != nil {
		dst.LimitRequests = src.LimitRequests
	}
	if src.LimitTokens != nil {
		dst.LimitTokens = src.LimitTokens
	}
	if !src.ResetsAt.IsZero() {
		dst.ResetsAt = src.ResetsAt
	}
	if src.Balance != nil {
		dst.Balance = src.Balance
	}
	if src.Currency != "" {
		dst.Currency = src.Currency
	}
	if !src.At.IsZero() {
		dst.At = src.At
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
	state.ensure(now)
	return snapshotLocked(state), true
}

func snapshotLocked(state *keyState) Snapshot {
	snap := Snapshot{
		Rule:     state.rule,
		Upstream: state.obs,
	}
	if state.counter != nil {
		snap.RequestsInWindow = state.seededRequests + state.counter.reqTotal
		snap.TokensInWindow = state.seededTokens + state.counter.tokTotal
		if reset := state.counter.resetAt(); !reset.IsZero() {
			snap.WindowResetsAt = reset
		}
	}
	if !state.seededUntil.IsZero() {
		if snap.WindowResetsAt.IsZero() || state.seededUntil.Before(snap.WindowResetsAt) {
			snap.WindowResetsAt = state.seededUntil
		}
	}
	return snap
}

// Snapshots returns every key for the runtime-state writer, sorted by key id.
// Exhausted reports a key whose local quota cannot serve another request in
// the current window. The router skips such keys and the poller has no reason
// to spend a probe on them.
func (r *Registry) Exhausted(key domain.ProviderKey) bool {
	if r == nil || !key.Quota.Valid() {
		return false
	}
	snapshot, ok := r.Snapshot(key.ID)
	if !ok {
		return false
	}
	if key.Quota.Requests > 0 && snapshot.RequestsInWindow >= key.Quota.Requests {
		return true
	}
	return key.Quota.Tokens > 0 && snapshot.TokensInWindow >= key.Quota.Tokens
}

func (r *Registry) Snapshots() []KeySnapshot {
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()

	out := make([]KeySnapshot, 0, len(r.keys))
	for keyID, state := range r.keys {
		state.ensure(now)
		out = append(out, KeySnapshot{KeyID: keyID, Snapshot: snapshotLocked(state)})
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
