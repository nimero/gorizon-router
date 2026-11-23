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
}

type state struct {
	failures    int
	windowStart time.Time
	openUntil   time.Time
	trips       int
	probing     bool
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

// Allow reports whether the provider may receive a request now and, when it is
// open, how long remains before the first probe. Exactly one request is
// admitted when an open penalty expires.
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

// RecordFailure counts a connection error, timeout or 5xx. In the half-open
// state it reopens the breaker with the next penalty.
func (b *Breaker) RecordFailure(providerID int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.stateLocked(providerID)
	now := b.now()
	if !st.openUntil.IsZero() {
		if !st.probing {
			return
		}
		st.probing = false
		b.tripLocked(st, now)
		return
	}
	if st.windowStart.IsZero() || now.Sub(st.windowStart) > b.cfg.Window {
		st.failures = 0
		st.windowStart = now
	}
	st.failures++
	if st.failures >= b.cfg.Failures {
		b.tripLocked(st, now)
	}
}

func (b *Breaker) tripLocked(st *state, now time.Time) {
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
		}
	}
	return Snapshot{State: StateHalfOpen, Trips: st.trips, RetryAfter: 0, Failures: st.failures}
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
