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
