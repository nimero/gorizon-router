package proxy

import (
	"context"
	"net"
	"time"
)

// DefaultHealthInterval is the proxy pool ping cadence (TZ: "каждые X
// секунд", schema default 60).
const DefaultHealthInterval = 60 * time.Second

// HealthChecker pings every proxy with a TCP dial and publishes the result
// into the per-proxy alive flag and latency. A TCP dial measures
// reachability and RTT; the pool health_check_url column remains available
// for a later full-tunnel check.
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
	idx := h.state.idx.Load()
	for _, e := range idx.byID {
		h.checkOne(ctx, e)
	}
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
