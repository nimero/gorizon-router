package keypool_test

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/keypool"
)

var start = time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)

// clock is a settable time source shared by the pool and the test.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func newClock() *clock { return &clock{now: start} }

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func key(providerID, id int64, weight int) domain.ProviderKey {
	return domain.ProviderKey{
		ID:         id,
		ProviderID: providerID,
		Name:       fmt.Sprintf("key-%d", id),
		APIKey:     domain.Secret(fmt.Sprintf("sk-%d", id)),
		Weight:     weight,
		Status:     domain.KeyActive,
	}
}

func headers(kv ...string) http.Header {
	h := http.Header{}
	for i := 0; i < len(kv); i += 2 {
		h.Set(kv[i], kv[i+1])
	}
	return h
}

func acquireID(t *testing.T, pool *keypool.Pool) int64 {
	t.Helper()
	k, err := pool.Acquire()
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	return k.ID
}

func acquireIDs(t *testing.T, pool *keypool.Pool, n int) []int64 {
	t.Helper()
	ids := make([]int64, n)
	for i := range ids {
		ids[i] = acquireID(t, pool)
	}
	return ids
}

func TestRoundRobinCyclesThroughKeys(t *testing.T) {
	pool := keypool.New(domain.RotationRoundRobin,
		[]domain.ProviderKey{key(1, 1, 1), key(1, 2, 1), key(1, 3, 1)}, newClock().Now)

	got := acquireIDs(t, pool, 6)
	if want := []int64{1, 2, 3, 1, 2, 3}; !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestRoundRobinHonoursWeights(t *testing.T) {
	pool := keypool.New(domain.RotationRoundRobin,
		[]domain.ProviderKey{key(1, 1, 3), key(1, 2, 1)}, newClock().Now)

	counts := map[int64]int{}
	for _, id := range acquireIDs(t, pool, 8) {
		counts[id]++
	}
	if counts[1] != 6 || counts[2] != 2 {
		t.Errorf("counts = %v, want 6 for weight 3 and 2 for weight 1", counts)
	}
}

func TestLeastUsedSpreadsLoadEvenly(t *testing.T) {
	pool := keypool.New(domain.RotationLeastUsed,
		[]domain.ProviderKey{key(1, 1, 1), key(1, 2, 1), key(1, 3, 1)}, newClock().Now)

	counts := map[int64]int{}
	for _, id := range acquireIDs(t, pool, 6) {
		counts[id]++
	}
	for id := int64(1); id <= 3; id++ {
		if counts[id] != 2 {
			t.Errorf("key %d served %d times, want 2", id, counts[id])
		}
	}
}

func TestFailoverStaysOnPrimaryUntilItIsLimited(t *testing.T) {
	clk := newClock()
	pool := keypool.New(domain.RotationFailover,
		[]domain.ProviderKey{key(1, 1, 1), key(1, 2, 1)}, clk.Now)

	if got := acquireIDs(t, pool, 3); !slices.Equal(got, []int64{1, 1, 1}) {
		t.Fatalf("before any limit = %v, want the primary every time", got)
	}
	pool.Report(1, http.StatusTooManyRequests, headers("Retry-After", "60"))
	if got := acquireID(t, pool); got != 2 {
		t.Fatalf("with the primary limited, got key %d, want 2", got)
	}
	clk.Advance(60 * time.Second)
	if got := acquireID(t, pool); got != 1 {
		t.Errorf("after the window, got key %d, want the primary back", got)
	}
}

func TestRateLimitedKeyIsSkippedUntilItsWindowEnds(t *testing.T) {
	clk := newClock()
	pool := keypool.New(domain.RotationRoundRobin,
		[]domain.ProviderKey{key(1, 1, 1), key(1, 2, 1)}, clk.Now)

	pool.Report(1, http.StatusTooManyRequests, headers("Retry-After", "120"))

	clk.Advance(119 * time.Second)
	if got := acquireIDs(t, pool, 4); !slices.Equal(got, []int64{2, 2, 2, 2}) {
		t.Fatalf("inside the window = %v, want only key 2", got)
	}

	clk.Advance(time.Second)
	if got := acquireIDs(t, pool, 2); !slices.Contains(got, 1) {
		t.Errorf("at the window end = %v, want key 1 back", got)
	}
}

func TestCooldownDurationFromUpstreamHints(t *testing.T) {
	tests := []struct {
		name   string
		header http.Header
		want   time.Duration
	}{
		{"no hint uses the default", headers(), time.Minute},
		{"retry-after in seconds", headers("Retry-After", "90"), 90 * time.Second},
		{"retry-after as an http date", headers("Retry-After", start.Add(90*time.Second).Format(http.TimeFormat)), 90 * time.Second},
		{"reset as a duration", headers("x-ratelimit-reset-requests", "20s"), 20 * time.Second},
		{"reset as a timestamp", headers("anthropic-ratelimit-tokens-reset", start.Add(5*time.Minute).Format(time.RFC3339)), 5 * time.Minute},
		{"longest hint wins", headers("Retry-After", "30", "x-ratelimit-reset-tokens", "2m"), 2 * time.Minute},
		{"capped at thirty minutes", headers("Retry-After", "86400"), 30 * time.Minute},
		{"unparsable hint uses the default", headers("Retry-After", "soon"), time.Minute},
		{"past reset uses the default", headers("x-ratelimit-reset-requests", "-5s"), time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clk := newClock()
			pool := keypool.New(domain.RotationRoundRobin, []domain.ProviderKey{key(1, 1, 1)}, clk.Now)
			pool.Report(1, http.StatusTooManyRequests, tt.header)

			clk.Advance(tt.want - time.Second)
			if _, err := pool.Acquire(); !errors.Is(err, keypool.ErrNoKeyAvailable) {
				t.Fatalf("key served one second early")
			}
			clk.Advance(time.Second)
			if _, err := pool.Acquire(); err != nil {
				t.Errorf("key still cooling at %v: %v", tt.want, err)
			}
		})
	}
}

func TestUnauthorizedAndPaymentRequiredKillTheKey(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusPaymentRequired} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			clk := newClock()
			pool := keypool.New(domain.RotationRoundRobin,
				[]domain.ProviderKey{key(1, 1, 1), key(1, 2, 1)}, clk.Now)

			pool.Report(1, status, nil)
			clk.Advance(365 * 24 * time.Hour)
			if got := acquireIDs(t, pool, 4); !slices.Equal(got, []int64{2, 2, 2, 2}) {
				t.Errorf("served %v after the kill, want only key 2", got)
			}
		})
	}
}

func TestRateLimitDoesNotReviveADeadKey(t *testing.T) {
	clk := newClock()
	pool := keypool.New(domain.RotationRoundRobin, []domain.ProviderKey{key(1, 1, 1)}, clk.Now)

	pool.Report(1, http.StatusUnauthorized, nil)
	pool.Report(1, http.StatusTooManyRequests, headers("Retry-After", "1"))
	clk.Advance(time.Hour)
	if _, err := pool.Acquire(); !errors.Is(err, keypool.ErrNoKeyAvailable) {
		t.Errorf("err = %v, want ErrNoKeyAvailable for a dead key", err)
	}
}

func TestServerErrorsDoNotTouchTheKey(t *testing.T) {
	pool := keypool.New(domain.RotationRoundRobin, []domain.ProviderKey{key(1, 1, 1)}, newClock().Now)

	pool.Report(1, http.StatusInternalServerError, nil)
	pool.Report(1, http.StatusBadGateway, nil)
	if got := acquireID(t, pool); got != 1 {
		t.Errorf("key = %d after 5xx, want 1 still in rotation", got)
	}
}

func TestRetryAfterReportsTheNearestCooldown(t *testing.T) {
	clk := newClock()
	pool := keypool.New(domain.RotationRoundRobin,
		[]domain.ProviderKey{key(1, 1, 1), key(1, 2, 1)}, clk.Now)
	pool.Report(1, http.StatusTooManyRequests, headers("Retry-After", "30"))
	pool.Report(2, http.StatusTooManyRequests, headers("Retry-After", "10"))

	wait, ok := pool.RetryAfter()
	if !ok || wait != 10*time.Second {
		t.Fatalf("RetryAfter = %v, %v; want 10s", wait, ok)
	}
	clk.Advance(10 * time.Second)
	if wait, ok := pool.RetryAfter(); !ok || wait != 0 {
		t.Errorf("RetryAfter after the window = %v, %v; want 0", wait, ok)
	}
}

func TestRetryAfterWhereIgnoresAvailableFilteredKeys(t *testing.T) {
	clk := newClock()
	pool := keypool.New(domain.RotationRoundRobin,
		[]domain.ProviderKey{key(1, 1, 1), key(1, 2, 1)}, clk.Now)
	pool.Report(1, http.StatusTooManyRequests, headers("Retry-After", "30"))

	wait, ok := pool.RetryAfterWhere(func(candidate domain.ProviderKey) bool { return candidate.ID == 1 })
	if !ok || wait != 30*time.Second {
		t.Fatalf("filtered RetryAfter = %v, %v; want the cooldown of key 1", wait, ok)
	}
	if wait, ok := pool.RetryAfterWhere(func(candidate domain.ProviderKey) bool { return candidate.ID == 2 }); !ok || wait != 0 {
		t.Errorf("available filtered key = %v, %v; want 0", wait, ok)
	}
}

func TestAcquireFailsWhenEveryKeyIsCoolingAndRecoversAtTheEarliestEnd(t *testing.T) {
	clk := newClock()
	pool := keypool.New(domain.RotationRoundRobin,
		[]domain.ProviderKey{key(1, 1, 1), key(1, 2, 1)}, clk.Now)
	pool.Report(1, http.StatusTooManyRequests, headers("Retry-After", "30"))
	pool.Report(2, http.StatusTooManyRequests, headers("Retry-After", "10"))

	if _, err := pool.Acquire(); !errors.Is(err, keypool.ErrNoKeyAvailable) {
		t.Fatalf("err = %v, want ErrNoKeyAvailable", err)
	}
	clk.Advance(10 * time.Second)
	if got := acquireID(t, pool); got != 2 {
		t.Errorf("key = %d, want 2, the first one out of cooldown", got)
	}
}

func TestReportForUnknownKeyChangesNothing(t *testing.T) {
	pool := keypool.New(domain.RotationRoundRobin, []domain.ProviderKey{key(1, 1, 1)}, newClock().Now)

	pool.Report(99, http.StatusUnauthorized, nil)
	if got := acquireID(t, pool); got != 1 {
		t.Errorf("key = %d, want 1", got)
	}
}

func TestAcquireHandsOutTheCredential(t *testing.T) {
	pool := keypool.New(domain.RotationRoundRobin, []domain.ProviderKey{key(1, 1, 1)}, newClock().Now)

	k, err := pool.Acquire()
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	if k.APIKey.Reveal() != "sk-1" {
		t.Errorf("credential = %q, want sk-1", k.APIKey.Reveal())
	}
}

// Workers acquire and report while time advances; -race proves the pool
// state is only touched under its lock.
func TestConcurrentAcquireAndReportAreRaceFree(t *testing.T) {
	clk := newClock()
	pool := keypool.New(domain.RotationRoundRobin,
		[]domain.ProviderKey{key(1, 1, 1), key(1, 2, 1), key(1, 3, 1)}, clk.Now)

	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				k, err := pool.Acquire()
				if err != nil {
					if !errors.Is(err, keypool.ErrNoKeyAvailable) {
						t.Errorf("Acquire: %v", err)
					}
					continue
				}
				if i%3 == 0 {
					pool.Report(k.ID, http.StatusTooManyRequests, headers("Retry-After", "1"))
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			clk.Advance(time.Second)
		}
	}()
	wg.Wait()
}
