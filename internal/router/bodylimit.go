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

// acquire books enough slots for n bytes. It reports false when the request is
// canceled or the body alone exceeds the whole budget.
func (l *bodyLimiter) acquire(ctx context.Context, n int64) bool {
	if l == nil || n <= 0 {
		return true
	}
	need := int((n + bodySlotBytes - 1) / bodySlotBytes)
	if need > cap(l.slots) {
		return false
	}
	for i := 0; i < need; i++ {
		select {
		case l.slots <- struct{}{}:
		case <-ctx.Done():
			for ; i > 0; i-- {
				<-l.slots
			}
			return false
		}
	}
	return true
}

func (l *bodyLimiter) release(n int64) {
	if l == nil || n <= 0 {
		return
	}
	need := int((n + bodySlotBytes - 1) / bodySlotBytes)
	for i := 0; i < need; i++ {
		select {
		case <-l.slots:
		default:
			return
		}
	}
}

func (l *bodyLimiter) budget() int64 {
	if l == nil {
		return 0
	}
	return int64(cap(l.slots)) * bodySlotBytes
}
