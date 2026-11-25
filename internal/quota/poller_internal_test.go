package quota

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"gorizon-router/internal/domain"
)

func TestPollerBacksOffAfterRepeatedFailures(t *testing.T) {
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "down", http.StatusInternalServerError)
	}))
	defer srv.Close()

	now := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	reg := NewRegistry(func() time.Time { return now })
	reg.Sync([]domain.ProviderKey{{ID: 1, ProviderID: 1, Status: domain.KeyActive}})
	poller := NewPoller(reg, srv.Client(), time.Hour)
	poller.now = func() time.Time { return now }
	provider := domain.Provider{ID: 1, Name: "p", Type: "custom", BaseURL: srv.URL,
		BalanceProbe: domain.BalanceProbe{Path: "/balance", Method: "GET",
			Fields: domain.BalanceProbeFields{Balance: "balance"}, Interval: "1m"}}
	keys := []domain.ProviderKey{{ID: 1, ProviderID: 1, Status: domain.KeyActive}}

	poller.PollOnce(context.Background(), []domain.Provider{provider}, keys)
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", calls.Load())
	}
	now = now.Add(30 * time.Second)
	poller.PollOnce(context.Background(), []domain.Provider{provider}, keys)
	if calls.Load() != 1 {
		t.Fatalf("calls before the retry = %d, want 1", calls.Load())
	}
	now = now.Add(30 * time.Second)
	poller.PollOnce(context.Background(), []domain.Provider{provider}, keys)
	if calls.Load() != 2 {
		t.Fatalf("calls after the retry = %d, want 2", calls.Load())
	}
	now = now.Add(time.Minute)
	poller.PollOnce(context.Background(), []domain.Provider{provider}, keys)
	if calls.Load() != 2 {
		t.Fatalf("calls before the second backoff = %d, want 2", calls.Load())
	}
	now = now.Add(time.Minute)
	poller.PollOnce(context.Background(), []domain.Provider{provider}, keys)
	if calls.Load() != 3 {
		t.Fatalf("calls after the second backoff = %d, want 3", calls.Load())
	}
}
