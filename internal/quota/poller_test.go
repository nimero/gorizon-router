package quota_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/quota"
)

func TestPollerRecordsConfiguredBalance(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"usage":1.5,"limit":20}}`))
	}))
	defer srv.Close()

	reg := quota.NewRegistry(newClock().Now)
	reg.Sync([]domain.ProviderKey{ruleKey(1, 0, 0, 0)})
	poller := quota.NewPoller(reg, srv.Client(), time.Hour)
	provider := balanceProvider(1, srv.URL, domain.BalanceProbe{
		Path: "/api/v1/auth/key", Method: "GET",
		Fields: domain.BalanceProbeFields{Total: "data.limit", Used: "data.usage"}, Currency: "USD",
	})
	poller.PollOnce(context.Background(), []domain.Provider{provider}, []domain.ProviderKey{balanceKey(1, 1, "sk-or")})

	snap, ok := reg.Snapshot(1)
	if !ok {
		t.Fatal("key 1 missing")
	}
	if snap.Upstream.Balance == nil || *snap.Upstream.Balance != 18.5 {
		t.Errorf("balance = %v, want 18.5", snap.Upstream.Balance)
	}
}

func TestPollerSkipsProvidersWithoutAProbe(t *testing.T) {
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
	}))
	defer srv.Close()

	reg := quota.NewRegistry(newClock().Now)
	reg.Sync([]domain.ProviderKey{ruleKey(1, 0, 0, 0)})
	poller := quota.NewPoller(reg, srv.Client(), time.Hour)
	poller.PollOnce(context.Background(),
		[]domain.Provider{balanceProvider(1, srv.URL, domain.BalanceProbe{})},
		[]domain.ProviderKey{balanceKey(1, 1, "sk")})

	if calls.Load() != 0 {
		t.Errorf("endpoint called %d times without a probe", calls.Load())
	}
}

func TestPollerProbeFailureDoesNotStopOtherKeys(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"nope"}`))
			return
		}
		_, _ = w.Write([]byte(`{"balance":5}`))
	}))
	defer srv.Close()

	reg := quota.NewRegistry(newClock().Now)
	reg.Sync([]domain.ProviderKey{ruleKey(1, 0, 0, 0), ruleKey(2, 0, 0, 0)})
	poller := quota.NewPoller(reg, srv.Client(), time.Hour)
	providers := []domain.Provider{
		balanceProvider(1, srv.URL, domain.BalanceProbe{Path: "/bad", Fields: domain.BalanceProbeFields{Balance: "balance"}}),
		balanceProvider(2, srv.URL, domain.BalanceProbe{Path: "/good", Fields: domain.BalanceProbeFields{Balance: "balance"}}),
	}
	keys := []domain.ProviderKey{balanceKey(1, 1, "sk-bad"), balanceKey(2, 2, "sk-good")}
	poller.PollOnce(context.Background(), providers, keys)

	if snap, ok := reg.Snapshot(1); !ok || snap.Upstream.Balance != nil {
		t.Errorf("failed key observation = %+v", snap)
	}
	if snap, ok := reg.Snapshot(2); !ok || snap.Upstream.Balance == nil || *snap.Upstream.Balance != 5 {
		t.Errorf("healthy key observation = %+v", snap)
	}
	if keys[0].Status != domain.KeyActive {
		t.Errorf("failed probe changed key status to %s", keys[0].Status)
	}
}

func TestPollerRunStopsAfterCancel(t *testing.T) {
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"balance":5}`))
	}))
	defer srv.Close()

	reg := quota.NewRegistry(newClock().Now)
	reg.Sync([]domain.ProviderKey{ruleKey(1, 0, 0, 0)})
	poller := quota.NewPoller(reg, srv.Client(), 10*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		poller.Run(ctx, func() ([]domain.Provider, []domain.ProviderKey) {
			return []domain.Provider{balanceProvider(1, srv.URL, domain.BalanceProbe{
					Path: "/balance", Fields: domain.BalanceProbeFields{Balance: "balance"},
				})},
				[]domain.ProviderKey{balanceKey(1, 1, "sk")}
		})
		close(done)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for calls.Load() < 1 {
		if time.Now().After(deadline) {
			t.Fatal("poller never ran a probe")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("poller did not stop after cancel")
	}
}

// A key that cannot serve a request has no balance worth polling: disabled,
// exhausted and locally spent keys are skipped.
func TestPollerSkipsInactiveAndExhaustedKeys(t *testing.T) {
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"value":5}`))
	}))
	defer srv.Close()

	probe := domain.BalanceProbe{Path: "/balance", Method: "GET", Fields: domain.BalanceProbeFields{Balance: "value"}}

	active := balanceKey(1, 1, "sk-active")
	disabled := balanceKey(2, 1, "sk-disabled")
	disabled.Status = domain.KeyDisabled
	exhausted := balanceKey(3, 1, "sk-exhausted")
	exhausted.Status = domain.KeyExhausted
	spent := balanceKey(4, 1, "sk-spent")
	spent.Quota = domain.QuotaRule{Requests: 1, Window: time.Hour}

	reg := quota.NewRegistry(newClock().Now)
	reg.Sync([]domain.ProviderKey{active, disabled, exhausted, spent})
	reg.Record(spent.ID, 0)

	poller := quota.NewPoller(reg, srv.Client(), time.Hour)
	poller.PollOnce(context.Background(),
		[]domain.Provider{balanceProvider(1, srv.URL, probe)},
		[]domain.ProviderKey{active, disabled, exhausted, spent})

	if calls.Load() != 1 {
		t.Errorf("endpoint calls = %d, want only the active key polled", calls.Load())
	}
	if snap, ok := reg.Snapshot(disabled.ID); ok && snap.Upstream.Balance != nil {
		t.Errorf("disabled key was polled: balance %v", *snap.Upstream.Balance)
	}
}
