package proxy

import (
	"context"
	"io"
	"net/http"
	"sync"
	"time"

	"gorizon-router/internal/netguard"
)

// DefaultHealthInterval is the proxy ping cadence.
const DefaultHealthInterval = 60 * time.Second

// HealthChecker probes each proxy through its health_check_url, which also
// proves credentials; 407 counts as down. Without a URL it only dials TCP.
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
	if e.healthCheckURL != "" {
		client := &http.Client{
			Transport: e.transport(),
			Timeout:   h.timeout,
			// A 3xx proves the tunnel works. Following it would let the probe
			// reach a host that was never configured as the health target.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.healthCheckURL, nil)
		if err != nil {
			e.alive.Store(false)
			e.checkedAt.Store(time.Now().Unix())
			return
		}
		resp, err := client.Do(req)
		if err != nil {
			e.alive.Store(false)
			e.checkedAt.Store(time.Now().Unix())
			return
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		resp.Body.Close()
		// A 401/403/404/429 proves the tunnel reached the target. Only a
		// proxy-level failure (407 auth or a 5xx from the proxy) is fatal.
		if resp.StatusCode == http.StatusProxyAuthRequired || resp.StatusCode >= http.StatusInternalServerError {
			e.alive.Store(false)
			e.checkedAt.Store(time.Now().Unix())
			return
		}
		e.latency.Store(time.Since(start).Milliseconds())
		e.alive.Store(true)
		e.checkedAt.Store(time.Now().Unix())
		return
	}

	dialer := netguard.Dialer()
	dialer.Timeout = h.timeout
	conn, err := dialer.DialContext(ctx, "tcp", e.url.Host)
	if err != nil {
		e.alive.Store(false)
		e.checkedAt.Store(time.Now().Unix())
		return
	}
	conn.Close()
	e.latency.Store(time.Since(start).Milliseconds())
	e.alive.Store(true)
	e.checkedAt.Store(time.Now().Unix())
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
