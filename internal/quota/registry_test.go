package quota_test

import (
	"sync"
	"testing"
	"time"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/quota"
)

var start = time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)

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

func ruleKey(id int64, requests, tokens int64, window time.Duration) domain.ProviderKey {
	return domain.ProviderKey{
		ID:         id,
		ProviderID: 1,
		Name:       "key",
		Status:     domain.KeyActive,
		Quota:      domain.QuotaRule{Requests: requests, Tokens: tokens, Window: window},
	}
}

func TestRollingWindowCountsRequestsAndExpiresThem(t *testing.T) {
	clk := newClock()
	reg := quota.NewRegistry(clk.Now)
	reg.Sync([]domain.ProviderKey{ruleKey(1, 45, 0, 5*time.Hour)})

	for i := 0; i < 44; i++ {
		reg.Record(1, 0)
	}
	snap, ok := reg.Snapshot(1)
	if !ok {
		t.Fatal("key 1 missing")
	}
	if snap.RequestsInWindow != 44 {
		t.Errorf("requests in window = %d, want 44", snap.RequestsInWindow)
	}
	if want := start.Add(5 * time.Hour); !snap.WindowResetsAt.Equal(want) {
		t.Errorf("reset at = %v, want %v", snap.WindowResetsAt, want)
	}

	clk.Advance(5 * time.Hour)
	snap, _ = reg.Snapshot(1)
	if snap.RequestsInWindow != 0 || !snap.WindowResetsAt.IsZero() {
		t.Errorf("after the window = %+v, want an empty window", snap)
	}
}

func TestRollingWindowCountsTokens(t *testing.T) {
	clk := newClock()
	reg := quota.NewRegistry(clk.Now)
	reg.Sync([]domain.ProviderKey{ruleKey(1, 0, 1000, time.Hour)})

	reg.Record(1, 400)
	reg.Record(1, 250)
	snap, _ := reg.Snapshot(1)
	if snap.TokensInWindow != 650 {
		t.Errorf("tokens in window = %d, want 650", snap.TokensInWindow)
	}

	clk.Advance(time.Hour)
	snap, _ = reg.Snapshot(1)
	if snap.TokensInWindow != 0 {
		t.Errorf("tokens after the window = %d, want 0", snap.TokensInWindow)
	}
}

func TestRollingWindowExpiresBucketsWithoutAFullRingReset(t *testing.T) {
	clk := newClock()
	reg := quota.NewRegistry(clk.Now)
	reg.Sync([]domain.ProviderKey{ruleKey(1, 2, 500, 2*time.Minute)})
	reg.Record(1, 100)
	reg.Record(1, 200)

	for second := 1; second <= 180; second++ {
		clk.Advance(time.Second)
		snap, _ := reg.Snapshot(1)
		if second < 120 {
			if snap.RequestsInWindow != 2 || snap.TokensInWindow != 300 {
				t.Fatalf("after %ds = requests %d tokens %d, want the window kept", second, snap.RequestsInWindow, snap.TokensInWindow)
			}
			continue
		}
		if snap.RequestsInWindow != 0 || snap.TokensInWindow != 0 {
			t.Fatalf("after %ds = requests %d tokens %d, want an empty window", second, snap.RequestsInWindow, snap.TokensInWindow)
		}
	}
}

func TestRecordWithoutARuleCountsNothing(t *testing.T) {
	reg := quota.NewRegistry(newClock().Now)
	reg.Sync([]domain.ProviderKey{{ID: 1, ProviderID: 1, Status: domain.KeyActive}})

	reg.Record(1, 100)

	snap, ok := reg.Snapshot(1)
	if !ok {
		t.Fatal("key 1 missing")
	}
	if snap.RequestsInWindow != 0 || snap.TokensInWindow != 0 {
		t.Errorf("counted usage without a rule: %+v", snap)
	}
}

// A config reload must not reset a rolling window, otherwise a busy
// subscription key would look unused every sync.
func TestSyncKeepsWindowState(t *testing.T) {
	clk := newClock()
	reg := quota.NewRegistry(clk.Now)
	keys := []domain.ProviderKey{ruleKey(1, 45, 0, 5*time.Hour)}
	reg.Sync(keys)

	reg.Record(1, 0)
	reg.Record(1, 0)
	reg.Sync(keys)

	snap, _ := reg.Snapshot(1)
	if snap.RequestsInWindow != 2 {
		t.Errorf("requests after reload = %d, want 2 kept", snap.RequestsInWindow)
	}
}

func TestSyncUpdatesTheRuleAndDropsRemovedKeys(t *testing.T) {
	clk := newClock()
	reg := quota.NewRegistry(clk.Now)
	reg.Sync([]domain.ProviderKey{ruleKey(1, 45, 0, 5*time.Hour), ruleKey(2, 10, 0, time.Hour)})

	reg.Record(1, 0)
	reg.Sync([]domain.ProviderKey{ruleKey(1, 10, 0, time.Hour)})

	snap, ok := reg.Snapshot(1)
	if !ok {
		t.Fatal("key 1 missing")
	}
	if snap.Rule.Requests != 10 {
		t.Errorf("rule requests = %d, want 10 from the reload", snap.Rule.Requests)
	}
	if snap.RequestsInWindow != 1 {
		t.Errorf("requests = %d, want the existing count kept", snap.RequestsInWindow)
	}
	if _, ok := reg.Snapshot(2); ok {
		t.Error("key 2 still present after removal")
	}
}

func TestObserveMergesHeadersWithoutErasingThePollerBalance(t *testing.T) {
	clk := newClock()
	reg := quota.NewRegistry(clk.Now)
	reg.Sync([]domain.ProviderKey{ruleKey(1, 45, 1000, 5*time.Hour)})

	balance := 12.5
	reg.Observe(1, quota.Observation{Balance: &balance, Currency: "USD", At: start})
	remaining := int64(7)
	reg.Observe(1, quota.Observation{RemainingRequests: &remaining, At: start.Add(time.Second)})

	snap, ok := reg.Snapshot(1)
	if !ok {
		t.Fatal("key 1 missing")
	}
	if snap.Upstream.Balance == nil || *snap.Upstream.Balance != balance || snap.Upstream.Currency != "USD" {
		t.Errorf("balance = %v %q, want the polled value kept", snap.Upstream.Balance, snap.Upstream.Currency)
	}
	if snap.Upstream.RemainingRequests == nil || *snap.Upstream.RemainingRequests != remaining {
		t.Errorf("remaining = %v, want the header value", snap.Upstream.RemainingRequests)
	}
}

func TestSnapshotCarriesTheUpstreamObservation(t *testing.T) {
	clk := newClock()
	reg := quota.NewRegistry(clk.Now)
	reg.Sync([]domain.ProviderKey{ruleKey(1, 45, 0, 5*time.Hour)})

	remaining := int64(7)
	reset := start.Add(time.Minute)
	reg.Observe(1, quota.Observation{RemainingRequests: &remaining, ResetsAt: reset, At: start})

	snap, _ := reg.Snapshot(1)
	if snap.Upstream.RemainingRequests == nil || *snap.Upstream.RemainingRequests != 7 {
		t.Errorf("upstream remaining = %v, want 7", snap.Upstream.RemainingRequests)
	}
	if !snap.Upstream.ResetsAt.Equal(reset) {
		t.Errorf("upstream reset = %v, want %v", snap.Upstream.ResetsAt, reset)
	}
}

func TestObserveUnknownKeyIsIgnored(t *testing.T) {
	reg := quota.NewRegistry(newClock().Now)
	reg.Sync([]domain.ProviderKey{ruleKey(1, 45, 0, 5*time.Hour)})

	reg.Observe(9, quota.Observation{})
	if _, ok := reg.Snapshot(9); ok {
		t.Error("observation created a key")
	}
}

// Requests, observations, reads and config reloads run together; -race
// checks the registry lock.
func TestConcurrentRecordObserveAndSyncAreRaceFree(t *testing.T) {
	clk := newClock()
	reg := quota.NewRegistry(clk.Now)
	keys := []domain.ProviderKey{ruleKey(1, 45, 0, 5*time.Hour)}

	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				reg.Record(1, int64(i))
				reg.Observe(1, quota.Observation{At: clk.Now()})
				_, _ = reg.Snapshot(1)
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			reg.Sync(keys)
			clk.Advance(time.Second)
		}
	}()
	wg.Wait()
}

func TestSnapshotsRestoreAndExpireSeededWindow(t *testing.T) {
	clk := newClock()
	reg := quota.NewRegistry(clk.Now)
	reg.Sync([]domain.ProviderKey{ruleKey(1, 45, 1000, 5*time.Hour)})
	reg.Record(1, 100)
	reg.Record(1, 200)
	balance := 12.5
	reg.Observe(1, quota.Observation{Balance: &balance, Currency: "USD", At: start})

	snaps := reg.Snapshots()
	if len(snaps) != 1 || snaps[0].KeyID != 1 {
		t.Fatalf("snapshots = %+v", snaps)
	}
	saved := snaps[0].Snapshot
	if saved.RequestsInWindow != 2 || saved.TokensInWindow != 300 || !saved.WindowResetsAt.Equal(start.Add(5*time.Hour)) {
		t.Errorf("saved snapshot = %+v", saved)
	}

	restored := quota.NewRegistry(clk.Now)
	restored.Sync([]domain.ProviderKey{ruleKey(1, 45, 1000, 5*time.Hour)})
	restored.Restore(map[int64]quota.Snapshot{1: saved})
	snap, _ := restored.Snapshot(1)
	if snap.RequestsInWindow != 2 || snap.TokensInWindow != 300 || snap.Upstream.Balance == nil || *snap.Upstream.Balance != 12.5 {
		t.Errorf("restored snapshot = %+v", snap)
	}

	clk.Advance(5*time.Hour + time.Second)
	snap, _ = restored.Snapshot(1)
	if snap.RequestsInWindow != 0 || snap.TokensInWindow != 0 || !snap.WindowResetsAt.IsZero() {
		t.Errorf("expired seeded window = %+v", snap)
	}
}
