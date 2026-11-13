package proxy

import (
	"context"
	"net"
	"sync"
	"time"
)

// DefaultHealthInterval is the proxy ping cadence.
const DefaultHealthInterval = 60 * time.Second

// HealthChecker dials each proxy over TCP and records alive state and RTT.
// The pool health_check_url is not used yet: a dial checks reachability only.
type HealthChecker struct {
	state   *State
	timeout time.Duration
}

// NewHealthChecker returns a checker with the given dial timeout.
func NewHealthChecker(state *State, timeout time.Duration) *HealthChecker {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	return &HealthChecker{state: state, timeout: timeout}
}

// Check runs one pass over the current topology.
func (h *HealthChecker) Check(ctx context.Context) {
	h.checkMatching(ctx, func(*entry) bool { return true })
}

// CheckPool runs one pass over a single pool, for the admin ping button.
func (h *HealthChecker) CheckPool(ctx context.Context, poolID int64) {
	h.checkMatching(ctx, func(e *entry) bool { return e.poolID == poolID })
}

func (h *HealthChecker) checkMatching(ctx context.Context, match func(*entry) bool) {
	idx := h.state.idx.Load()
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for _, e := range idx.byID {
		if !match(e) {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(e *entry) {
			defer wg.Done()
			defer func() { <-sem }()
			h.checkOne(ctx, e)
		}(e)
	}
	wg.Wait()
}

func (h *HealthChecker) checkOne(ctx context.Context, e *entry) {
	start := time.Now()
	conn, err := (&net.Dialer{Timeout: h.timeout}).DialContext(ctx, "tcp", e.url.Host)
	if err != nil {
		e.alive.Store(false)
		return
	}
	conn.Close()
	e.latency.Store(time.Since(start).Milliseconds())
	e.alive.Store(true)
}

// Run pings immediately and then every interval until ctx is cancelled.
// A failed pass never stops the worker.
func (h *HealthChecker) Run(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = DefaultHealthInterval
	}
	h.Check(ctx)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.Check(ctx)
		}
	}
}
