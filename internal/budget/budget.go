// Package budget tracks client key spending in memory between runtime
// flushes. The request path never waits for SQLite.
package budget

import (
	"sync"
	"time"

	"gorizon-router/internal/domain"
)

type entry struct {
	used        float64
	period      domain.ResetPeriod
	windowStart time.Time
}

// Snapshot is one key's spend state for persistence.
type Snapshot struct {
	KeyID       int64
	Used        float64
	WindowStart time.Time
}

// Ledger holds live spending per client key.
type Ledger struct {
	mu      sync.Mutex
	now     func() time.Time
	entries map[int64]*entry
}

// New returns an empty ledger.
func New(now func() time.Time) *Ledger {
	if now == nil {
		now = time.Now
	}
	return &Ledger{now: now, entries: map[int64]*entry{}}
}

// Sync aligns the ledger with the current client keys: deleted keys are
// dropped, live spend is preserved, and new keys start from their stored value.
func (l *Ledger) Sync(keys []domain.ClientKey) {
	l.mu.Lock()
	defer l.mu.Unlock()

	next := make(map[int64]*entry, len(keys))
	for _, key := range keys {
		if existing, ok := l.entries[key.ID]; ok {
			existing.period = key.ResetPeriod
			next[key.ID] = existing
			continue
		}
		start := key.BudgetWindowStart
		if start.IsZero() {
			start = l.now()
		}
		next[key.ID] = &entry{used: key.BudgetUsed, period: key.ResetPeriod, windowStart: start}
	}
	l.entries = next
}

// Used returns the key's spend in the current reset window.
func (l *Ledger) Used(id int64) float64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entries[id]
	if e == nil {
		return 0
	}
	l.roll(e)
	return e.used
}

// Add charges cost to the key. Negative costs are ignored.
func (l *Ledger) Add(id int64, cost float64) {
	if cost <= 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entries[id]
	if e == nil {
		e = &entry{period: domain.ResetNever, windowStart: l.now()}
		l.entries[id] = e
	}
	l.roll(e)
	e.used += cost
}

// Snapshots copies the live spend state for the persistence writer.
func (l *Ledger) Snapshots() []Snapshot {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]Snapshot, 0, len(l.entries))
	for id, e := range l.entries {
		l.roll(e)
		out = append(out, Snapshot{KeyID: id, Used: e.used, WindowStart: e.windowStart})
	}
	return out
}

// roll starts a new window when the calendar day or month changed.
func (l *Ledger) roll(e *entry) {
	now := l.now()
	switch e.period {
	case domain.ResetDaily:
		if now.UTC().Format("2006-01-02") != e.windowStart.UTC().Format("2006-01-02") {
			e.used = 0
			e.windowStart = now
		}
	case domain.ResetMonthly:
		nowUTC, startUTC := now.UTC(), e.windowStart.UTC()
		if nowUTC.Year() != startUTC.Year() || nowUTC.Month() != startUTC.Month() {
			e.used = 0
			e.windowStart = now
		}
	}
}
