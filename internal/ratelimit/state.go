package ratelimit

import (
	"slices"
	"time"
)

// State is the persistable content of one key's windows: counts by absolute
// bucket index (Unix seconds for RPM and TPM, Unix minutes for RPD).
type State struct {
	RPM map[int64]int64 `json:"rpm,omitempty"`
	RPD map[int64]int64 `json:"rpd,omitempty"`
	TPM map[int64]int64 `json:"tpm,omitempty"`
}

func (r *ring) snapshot(now int64) map[int64]int64 {
	r.advance(now)
	var out map[int64]int64
	for pos, value := range r.values {
		if value == 0 {
			continue
		}
		if out == nil {
			out = map[int64]int64{}
		}
		out[r.indexes[pos]] = value
	}
	return out
}

// restore replays saved buckets that are still inside the window.
func (r *ring) restore(saved map[int64]int64, now int64) {
	r.advance(now)
	indexes := make([]int64, 0, len(saved))
	for index, value := range saved {
		if value > 0 && index <= now && index > now-int64(len(r.values)) {
			indexes = append(indexes, index)
		}
	}
	slices.Sort(indexes)
	for _, index := range indexes {
		r.add(index, saved[index])
	}
}

func clockIndexes(now time.Time) (second, minute int64) {
	return now.Unix(), now.Unix() / 60
}

// Snapshots returns the live windows of every key for the runtime-state writer.
func (r *Registry) Snapshots() map[int64]State {
	r.mu.RLock()
	defer r.mu.RUnlock()
	second, minute := clockIndexes(r.now())
	out := make(map[int64]State, len(r.guards))
	for id, g := range r.guards {
		g.mu.Lock()
		out[id] = State{RPM: g.rpm.snapshot(second), RPD: g.rpd.snapshot(minute), TPM: g.tpm.snapshot(second)}
		g.mu.Unlock()
	}
	return out
}

// Restore loads saved windows into the keys known to Sync, so a restart does not
// hand every client a fresh allowance.
func (r *Registry) Restore(states map[int64]State) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	second, minute := clockIndexes(r.now())
	for id, state := range states {
		g := r.guards[id]
		if g == nil {
			continue
		}
		g.mu.Lock()
		g.rpm.restore(state.RPM, second)
		g.rpd.restore(state.RPD, minute)
		g.tpm.restore(state.TPM, second)
		g.mu.Unlock()
	}
}
