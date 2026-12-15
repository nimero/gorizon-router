// Package breaker trips a provider after consecutive upstream failures and
// reopens it after an exponentially growing penalty. State is in memory only.
package breaker

import (
	"sync"
	"time"
)

// State is the breaker position used by the admin UI and metrics.
type State int

const (
	StateClosed State = iota
	StateHalfOpen
	StateOpen
)

func (s State) String() string {
	switch s {
	case StateOpen:
		return "open"
	case StateHalfOpen:
		return "half-open"
	default:
		return "closed"
	}
}

// Config tunes failure counting and the penalty curve.
type Config struct {
	Failures int
	Window   time.Duration
	Base     time.Duration
	Max      time.Duration
}

// DefaultConfig matches the documented defaults: five failures in a minute,
// then 30s, 60s, 120s and so on up to 10 minutes.
func DefaultConfig() Config {
	return Config{Failures: 5, Window: time.Minute, Base: 30 * time.Second, Max: 10 * time.Minute}
}

func (c Config) normalized() Config {
	if c.Failures <= 0 {
		c.Failures = 5
	}
	if c.Window <= 0 {
		c.Window = time.Minute
	}
	if c.Base <= 0 {
		c.Base = 30 * time.Second
	}
	if c.Max <= 0 || c.Max < c.Base {
		c.Max = 10 * time.Minute
		if c.Max < c.Base {
			c.Max = c.Base
		}
	}
	return c
}

// Snapshot is one provider's breaker view.
type Snapshot struct {
	State      State
	Trips      int
	OpenUntil  time.Time
	RetryAfter time.Duration
	Failures   int
	// Reason is the most frequent failure kind behind the last trip; Tripped
	// is how many failures that trip took and Window the span they fell in.
	Reason  string
	Tripped int
	Window  time.Duration
}

type state struct {
	failures    int
	windowStart time.Time
	openUntil   time.Time
	trips       int
	probing     bool
	reasons     map[string]int
	reason      string
	tripped     int
}

// Breaker tracks per-provider state.
type Breaker struct {
	cfg    Config
	now    func() time.Time
	mu     sync.Mutex
	states map[int64]*state
}

// New returns an empty breaker. A zero config uses DefaultConfig.
func New(cfg Config, now func() time.Time) *Breaker {
	if now == nil {
		now = time.Now
	}
	return &Breaker{cfg: cfg.normalized(), now: now, states: map[int64]*state{}}
}

// Allow reports whether the provider may be tried, and the wait while it is open.
// Exactly one probe is admitted when the penalty expires.
func (b *Breaker) Allow(providerID int64) (bool, time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.stateLocked(providerID)
	now := b.now()
	if st.openUntil.IsZero() {
		return true, 0
	}
	if now.Before(st.openUntil) {
		return false, st.openUntil.Sub(now)
	}
	if st.probing {
		return false, time.Second
	}
	st.probing = true
	return true, 0
}

// RecordSuccess closes the breaker and resets the penalty sequence. A success
// from a request that started before the trip does not close an open breaker.
func (b *Breaker) RecordSuccess(providerID int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.stateLocked(providerID)
	if !st.openUntil.IsZero() && !st.probing {
		return
	}
	st.failures = 0
	st.windowStart = b.now()
	st.trips = 0
	st.openUntil = time.Time{}
	st.probing = false
}

func (b *Breaker) Config() Config {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.cfg
}

// Configure replaces the thresholds; counters and open penalties stay as they are.
func (b *Breaker) Configure(cfg Config) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.cfg = cfg.normalized()
}

// RecordFailure counts a connection error, timeout or 5xx. In the half-open
// state it reopens the breaker with the next penalty.
func (b *Breaker) RecordFailure(providerID int64) {
	b.RecordFailureReason(providerID, "")
}

func (b *Breaker) RecordFailureReason(providerID int64, reason string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.stateLocked(providerID)
	now := b.now()
	if !st.openUntil.IsZero() {
		if !st.probing {
			return
		}
		st.probing = false
		st.noteLocked(reason)
		b.tripLocked(st, now)
		return
	}
	if st.windowStart.IsZero() || now.Sub(st.windowStart) > b.cfg.Window {
		st.failures = 0
		st.reasons = nil
		st.windowStart = now
	}
	st.failures++
	st.noteLocked(reason)
	if st.failures >= b.cfg.Failures {
		b.tripLocked(st, now)
	}
}

func (st *state) noteLocked(reason string) {
	if reason == "" {
		return
	}
	if st.reasons == nil {
		st.reasons = map[string]int{}
	}
	st.reasons[reason]++
	if st.reason == "" || st.reasons[reason] >= st.reasons[st.reason] {
		st.reason = reason
	}
}

func (b *Breaker) tripLocked(st *state, now time.Time) {
	st.tripped = st.failures
	if st.tripped == 0 {
		st.tripped = 1
	}
	st.trips++
	penalty := b.cfg.Base
	for i := 1; i < st.trips; i++ {
		if penalty >= b.cfg.Max/2 {
			penalty = b.cfg.Max
			break
		}
		penalty *= 2
	}
	if penalty > b.cfg.Max {
		penalty = b.cfg.Max
	}
	st.openUntil = now.Add(penalty)
	st.failures = 0
	st.reasons = nil
	st.windowStart = now
	st.probing = false
}

// Snapshot returns the current state without consuming the probe slot.
func (b *Breaker) Snapshot(providerID int64) Snapshot {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.states[providerID]
	if st == nil {
		return Snapshot{State: StateClosed}
	}
	now := b.now()
	if st.openUntil.IsZero() {
		return Snapshot{State: StateClosed, Trips: st.trips, Failures: st.failures}
	}
	if now.Before(st.openUntil) {
		return Snapshot{
			State:      StateOpen,
			Trips:      st.trips,
			OpenUntil:  st.openUntil,
			RetryAfter: st.openUntil.Sub(now),
			Failures:   st.failures,
			Reason:     st.reason,
			Tripped:    st.tripped,
			Window:     b.cfg.Window,
		}
	}
	return Snapshot{State: StateHalfOpen, Trips: st.trips, Failures: st.failures, Reason: st.reason, Tripped: st.tripped, Window: b.cfg.Window}
}

// Release abandons an admitted probe without treating it as a success or a
// failure, for example when the client disconnected before the upstream spoke.
func (b *Breaker) Release(providerID int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.states[providerID]
	if st != nil && !st.openUntil.IsZero() {
		st.probing = false
	}
}

// Reset closes a provider immediately and clears the penalty sequence.
func (b *Breaker) Reset(providerID int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.states, providerID)
}

func (b *Breaker) stateLocked(providerID int64) *state {
	st := b.states[providerID]
	if st == nil {
		st = &state{}
		b.states[providerID] = st
	}
	return st
}
