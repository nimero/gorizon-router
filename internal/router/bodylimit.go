package router

import (
	"context"
	"errors"
)

// errServerBusy means buffered JSON bodies reached the configured budget.
var errServerBusy = errors.New("router: buffered request bodies are at capacity")

const bodySlotBytes = 64 << 10

// bodyLimiter caps the bytes held by concurrently buffered JSON bodies. The
// budget is split into fixed slots so acquisition is cancellation-safe.
type bodyLimiter struct {
	slots chan struct{}
}

func newBodyLimiter(limit int64) *bodyLimiter {
	count := limit / bodySlotBytes
	if count < 1 {
		count = 1
	}
	return &bodyLimiter{slots: make(chan struct{}, count)}
}

// slotCount rounds a byte total up to whole slots. A body without
// Content-Length grows one read at a time, so each read books the difference
// between the rounded totals instead of a fresh slot.
func (l *bodyLimiter) slotCount(n int64) int {
	if l == nil || n <= 0 {
		return 0
	}
	return int((n + bodySlotBytes - 1) / bodySlotBytes)
}

// acquire books every requested slot in one non-blocking pass. A partial
// acquisition is rolled back immediately, so concurrent requests cannot hold
// slots while waiting for the rest of the budget.
func (l *bodyLimiter) acquire(ctx context.Context, slots int) bool {
	if l == nil || slots <= 0 {
		return true
	}
	if slots > cap(l.slots) {
		return false
	}
	for i := 0; i < slots; i++ {
		select {
		case l.slots <- struct{}{}:
		case <-ctx.Done():
			l.release(i)
			return false
		default:
			l.release(i)
			return false
		}
	}
	return true
}

// release returns exactly the slots a caller booked. Callers that only know
// their byte total must round it the same way acquire did.
func (l *bodyLimiter) release(slots int) {
	if l == nil || slots <= 0 {
		return
	}
	for ; slots > 0; slots-- {
		select {
		case <-l.slots:
		default:
			return
		}
	}
}
