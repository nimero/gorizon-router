package breaker_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gorizon-router/internal/breaker"
)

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

func trip(t *testing.T, b *breaker.Breaker, clk *clock, id int64) time.Duration {
	t.Helper()
	for i := 0; i < 5; i++ {
		b.RecordFailure(id)
	}
	allowed, wait := b.Allow(id)
	if allowed {
		t.Fatal("breaker allowed a request after five failures")
	}
	if wait <= 0 {
		t.Fatal("open breaker reported no retry delay")
	}
	clk.Advance(wait)
	allowed, _ = b.Allow(id)
	if !allowed {
		t.Fatal("breaker did not admit the probe after the penalty")
	}
	return wait
}

func TestPenaltySequence(t *testing.T) {
	clk := &clock{now: time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)}
	b := breaker.New(breaker.DefaultConfig(), clk.Now)

	want := []time.Duration{30 * time.Second, 60 * time.Second, 120 * time.Second, 240 * time.Second, 480 * time.Second, 600 * time.Second}
	for i, expected := range want {
		got := trip(t, b, clk, 1)
		if got != expected {
			t.Errorf("penalty %d = %v, want %v", i+1, got, expected)
		}
		b.RecordFailure(1)
	}
}

func TestSuccessResetsTheSequence(t *testing.T) {
	clk := &clock{now: time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)}
	b := breaker.New(breaker.DefaultConfig(), clk.Now)
	if got := trip(t, b, clk, 1); got != 30*time.Second {
		t.Fatalf("first penalty = %v", got)
	}
	b.RecordSuccess(1)
	if snapshot := b.Snapshot(1); snapshot.State != breaker.StateClosed || snapshot.Trips != 0 {
		t.Errorf("snapshot after success = %+v", snapshot)
	}
	if got := trip(t, b, clk, 1); got != 30*time.Second {
		t.Errorf("penalty after success = %v, want 30s", got)
	}
}

func TestOnlyOneProbeIsAdmitted(t *testing.T) {
	clk := &clock{now: time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)}
	b := breaker.New(breaker.DefaultConfig(), clk.Now)
	for i := 0; i < 5; i++ {
		b.RecordFailure(1)
	}
	clk.Advance(31 * time.Second)

	var allowed atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _ := b.Allow(1); ok {
				allowed.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := allowed.Load(); got != 1 {
		t.Errorf("allowed probes = %d, want 1", got)
	}
}

func TestFailuresInsideTheWindowTripTheBreaker(t *testing.T) {
	clk := &clock{now: time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)}
	b := breaker.New(breaker.DefaultConfig(), clk.Now)
	for i := 0; i < 4; i++ {
		b.RecordFailure(1)
	}
	clk.Advance(61 * time.Second)
	b.RecordFailure(1)
	if ok, _ := b.Allow(1); !ok {
		t.Error("a failure outside the window tripped the breaker")
	}
}

func TestResetClosesOpenBreaker(t *testing.T) {
	clk := &clock{now: time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)}
	b := breaker.New(breaker.DefaultConfig(), clk.Now)
	for i := 0; i < 5; i++ {
		b.RecordFailure(1)
	}
	b.Reset(1)
	if ok, _ := b.Allow(1); !ok {
		t.Error("reset breaker stayed open")
	}
	if snapshot := b.Snapshot(1); snapshot.State != breaker.StateClosed || snapshot.Trips != 0 {
		t.Errorf("snapshot after reset = %+v", snapshot)
	}
}

func TestTripRemembersTheCommonCauseAndCanBeReconfigured(t *testing.T) {
	clk := &clock{now: time.Unix(1_000, 0)}
	b := breaker.New(breaker.Config{Failures: 3, Window: time.Minute, Base: 30 * time.Second, Max: 10 * time.Minute}, clk.Now)

	b.RecordFailureReason(1, "5xx")
	b.RecordFailureReason(1, "connect")
	b.RecordFailureReason(1, "connect")
	snapshot := b.Snapshot(1)
	if snapshot.State != breaker.StateOpen || snapshot.Reason != "connect" || snapshot.Tripped != 3 || snapshot.Window != time.Minute {
		t.Fatalf("snapshot = %+v, want an open breaker blaming connect after 3 failures in a minute", snapshot)
	}

	b.Reset(1)
	b.Configure(breaker.Config{Failures: 1, Window: time.Minute, Base: time.Minute, Max: time.Hour})
	b.RecordFailureReason(1, "timeout")
	if got := b.Snapshot(1); got.State != breaker.StateOpen || got.RetryAfter != time.Minute {
		t.Errorf("after Configure: %+v, want one failure to open for a minute", got)
	}
}
