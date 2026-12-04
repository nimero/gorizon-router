package proxy

import (
	"context"
	"io"
	"net/http"
	"sync"
	"time"

	"gorizon-router/internal/netguard"
)

const (
	// DefaultHealthTick is how often Run looks for proxies that are due.
	DefaultHealthTick = 5 * time.Second
	// DefaultHealthTimeout covers connecting to a remote proxy, the tunnel and
	// TLS to the target; a shorter budget reports slow working proxies as dead.
	DefaultHealthTimeout = 10 * time.Second
)

// HealthChecker probes each proxy through its health_check_url, which also
// proves credentials; 407 counts as down. Without a URL it only dials TCP.
type HealthChecker struct {
	state   *State
	timeout time.Duration
}

// NewHealthChecker returns a checker with the given probe timeout.
func NewHealthChecker(state *State, timeout time.Duration) *HealthChecker {
	if timeout <= 0 {
		timeout = DefaultHealthTimeout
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
	reason := h.probe(ctx, e)
	if reason == "" {
		e.latency.Store(time.Since(start).Milliseconds())
	}
	e.reason.Store(&reason)
	e.alive.Store(reason == "")
	e.checkedAt.Store(time.Now().Unix())
}

// probe returns an empty string for a working proxy, otherwise the reason code.
func (h *HealthChecker) probe(ctx context.Context, e *entry) string {
	if e.healthCheckURL == "" {
		dialer := netguard.Dialer()
		dialer.Timeout = h.timeout
		conn, err := dialer.DialContext(ctx, "tcp", e.url.Host)
		if err != nil {
			return failureReason(err, e.proto)
		}
		conn.Close()
		return ""
	}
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
		return ReasonOther
	}
	resp, err := client.Do(req)
	if err != nil {
		return failureReason(err, e.proto)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
	resp.Body.Close()
	// A 401/403/404/429 proves the tunnel reached the target. Only a
	// proxy-level failure (407 auth or a 5xx) is fatal.
	switch {
	case resp.StatusCode == http.StatusProxyAuthRequired:
		return ReasonAuth
	case resp.StatusCode >= http.StatusInternalServerError:
		return ReasonTargetError
	}
	return ""
}

// Run checks every proxy at once, then on each tick those whose pool interval
// has passed. A failed pass never stops the worker.
func (h *HealthChecker) Run(ctx context.Context, tick time.Duration) {
	if tick <= 0 {
		tick = DefaultHealthTick
	}
	h.Check(ctx)

	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			h.checkMatching(ctx, func(e *entry) bool { return e.due(now) })
		}
	}
}

// minHealthInterval keeps a mistyped interval from hammering a proxy.
const minHealthInterval = 5 * time.Second

func (e *entry) due(now time.Time) bool {
	if e.interval <= 0 {
		return true
	}
	return now.Unix()-e.checkedAt.Load() >= int64(max(e.interval, minHealthInterval)/time.Second)
}
