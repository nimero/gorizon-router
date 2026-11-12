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

func TestPollerRecordsBalances(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":{"usage":1.5,"limit":20}}`))
	}))
	defer srv.Close()

	reg := quota.NewRegistry(newClock().Now)
	reg.Sync([]domain.ProviderKey{ruleKey(1, 0, 0, 0)})
	poller := quota.NewPoller(reg, map[string]quota.Probe{
		"openrouter": quota.OpenRouterProbe{Client: srv.Client()},
	}, time.Hour)

	providers := []domain.Provider{pollProvider(1, "openrouter", srv.URL)}
	poller.PollOnce(context.Background(), providers, []domain.ProviderKey{pollKey(1, 1, "sk-or")})

	snap, ok := reg.Snapshot(1)
	if !ok {
		t.Fatal("key 1 missing")
	}
	if snap.Upstream.Balance == nil || *snap.Upstream.Balance != 18.5 {
		t.Errorf("balance = %v, want 18.5", snap.Upstream.Balance)
	}
}

func TestPollerSkipsProviderTypesWithoutAProbe(t *testing.T) {
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
	}))
	defer srv.Close()

	reg := quota.NewRegistry(newClock().Now)
	reg.Sync([]domain.ProviderKey{ruleKey(1, 0, 0, 0)})
	poller := quota.NewPoller(reg, map[string]quota.Probe{}, time.Hour)

	poller.PollOnce(context.Background(),
		[]domain.Provider{pollProvider(1, "opencode-go", srv.URL)},
		[]domain.ProviderKey{pollKey(1, 1, "sk")})

	if calls.Load() != 0 {
		t.Errorf("endpoint called %d times for an unsupported provider", calls.Load())
	}
}

func TestPollerKeepsRunningAfterProbeFailures(t *testing.T) {
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "upstream down", http.StatusInternalServerError)
	}))
	defer srv.Close()

	reg := quota.NewRegistry(newClock().Now)
	reg.Sync([]domain.ProviderKey{ruleKey(1, 0, 0, 0)})
	poller := quota.NewPoller(reg, map[string]quota.Probe{
		"openrouter": quota.OpenRouterProbe{Client: srv.Client()},
	}, 10*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		poller.Run(ctx, func() ([]domain.Provider, []domain.ProviderKey) {
			return []domain.Provider{pollProvider(1, "openrouter", srv.URL)},
				[]domain.ProviderKey{pollKey(1, 1, "sk-or")}
		})
		close(done)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for calls.Load() < 3 {
		if time.Now().After(deadline) {
			t.Fatal("poller stopped after a failed probe")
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
