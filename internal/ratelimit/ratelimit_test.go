package ratelimit_test

import (
	"sync"
	"testing"
	"time"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/ratelimit"
)

var start = time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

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

func clientKey(id, rpm, tpm int64) domain.ClientKey {
	return domain.ClientKey{ID: id, Name: "app", KeyHash: "hash", RPMLimit: rpm, TPMLimit: tpm}
}

func TestRPMWindow(t *testing.T) {
	clk := &clock{now: start}
	reg := ratelimit.NewRegistry(clk.Now)
	key := clientKey(1, 2, 0)
	reg.Sync([]domain.ClientKey{key})

	if !reg.Allow(key) || !reg.Allow(key) {
		t.Fatal("first two requests denied")
	}
	if reg.Allow(key) {
		t.Fatal("third request allowed above the RPM limit")
	}

	clk.Advance(time.Minute + time.Second)
	if !reg.Allow(key) {
		t.Error("request denied after the window expired")
	}
}

func TestRPDWindowSurvivesTheMinuteWindow(t *testing.T) {
	clk := &clock{now: start}
	reg := ratelimit.NewRegistry(clk.Now)
	key := domain.ClientKey{ID: 7, Name: "app", KeyHash: "hash", RPDLimit: 3}
	reg.Sync([]domain.ClientKey{key})

	for i := 0; i < 3; i++ {
		if !reg.Allow(key) {
			t.Fatalf("request %d denied under the RPD limit", i+1)
		}
		clk.Advance(2 * time.Minute)
	}
	if reg.Allow(key) {
		t.Fatal("fourth request allowed above the RPD limit")
	}

	clk.Advance(24 * time.Hour)
	if !reg.Allow(key) {
		t.Error("request denied after the daily window expired")
	}
}

func TestZeroLimitIsUnlimited(t *testing.T) {
	clk := &clock{now: start}
	reg := ratelimit.NewRegistry(clk.Now)
	key := clientKey(1, 0, 0)
	reg.Sync([]domain.ClientKey{key})

	for i := 0; i < 100; i++ {
		if !reg.Allow(key) {
			t.Fatal("unlimited key was denied")
		}
	}
}

func TestTPMWindow(t *testing.T) {
	clk := &clock{now: start}
	reg := ratelimit.NewRegistry(clk.Now)
	key := clientKey(1, 0, 10)
	reg.Sync([]domain.ClientKey{key})

	reg.RecordTokens(1, 4)
	reg.RecordTokens(1, 6)
	if reg.Allow(key) {
		t.Fatal("request allowed with the TPM window exhausted")
	}

	clk.Advance(time.Minute + time.Second)
	if !reg.Allow(key) {
		t.Error("request denied after the token window expired")
	}
}

// A reload must keep window counters: raising a limit does not erase usage,
// and lowering it applies to the current window immediately.
func TestSyncKeepsWindowCounters(t *testing.T) {
	clk := &clock{now: start}
	reg := ratelimit.NewRegistry(clk.Now)
	key := clientKey(1, 5, 0)
	reg.Sync([]domain.ClientKey{key})
	reg.Allow(key)
	reg.Allow(key)

	reg.Sync([]domain.ClientKey{clientKey(1, 2, 0)})
	if reg.Allow(key) {
		t.Fatal("lowered limit ignored the two counted requests")
	}

	reg.Sync([]domain.ClientKey{clientKey(1, 10, 0)})
	if !reg.Allow(key) {
		t.Error("raised limit denied a request under the new limit")
	}
}

func TestSyncDropsRemovedKeys(t *testing.T) {
	clk := &clock{now: start}
	reg := ratelimit.NewRegistry(clk.Now)
	reg.Sync([]domain.ClientKey{clientKey(1, 1, 0), clientKey(2, 1, 0)})
	reg.Allow(clientKey(1, 1, 0))

	reg.Sync([]domain.ClientKey{clientKey(1, 1, 0)})
	if !reg.Allow(clientKey(2, 1, 0)) {
		t.Error("key 2 was denied after removal from config")
	}
}

func BenchmarkAllow(b *testing.B) {
	reg := ratelimit.NewRegistry(nil)
	key := domain.ClientKey{ID: 1, Name: "bench", KeyHash: "hash", RPMLimit: 1_000_000, RPDLimit: 1_000_000, TPMLimit: 1_000_000_000}
	reg.Sync([]domain.ClientKey{key})
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		reg.Allow(key)
	}
}

func TestConcurrentAllowAndRecordAreRaceFree(t *testing.T) {
	clk := &clock{now: start}
	reg := ratelimit.NewRegistry(clk.Now)
	key := clientKey(1, 10_000, 10_000_000)
	reg.Sync([]domain.ClientKey{key})

	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				reg.Allow(key)
				reg.RecordTokens(1, 10)
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			reg.Sync([]domain.ClientKey{key})
			clk.Advance(time.Second)
		}
	}()
	wg.Wait()
}
