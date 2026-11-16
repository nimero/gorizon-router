package router_test

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gorizon-router/internal/budget"
	"gorizon-router/internal/currency"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/ratelimit"
)

func TestRPMRejectsTheSecondRequest(t *testing.T) {
	limits := ratelimit.NewRegistry(time.Now)
	f := newFixture(fixtureOpts{
		client: domain.ClientKey{ID: 1, Name: "app", KeyHash: hashKey(testClientKey), RPMLimit: 1},
		limits: limits,
	})
	srv := f.server(t)

	first := f.request(t, http.MethodGet, srv.URL+"/v1/models", nil, "")
	readBody(t, first)
	if first.StatusCode != http.StatusOK {
		t.Fatalf("first status = %d, want 200", first.StatusCode)
	}

	second := f.request(t, http.MethodGet, srv.URL+"/v1/models", nil, "")
	if second.StatusCode != http.StatusTooManyRequests {
		t.Errorf("second status = %d, want 429", second.StatusCode)
	}
	if second.Header.Get("Retry-After") != "60" {
		t.Errorf("Retry-After = %q, want 60", second.Header.Get("Retry-After"))
	}
}

func TestBudgetWindowResetIgnoresStaleSnapshot(t *testing.T) {
	now := time.Now()
	budgets := budget.New(func() time.Time { return now })
	client := domain.ClientKey{
		ID: 1, Name: "app", KeyHash: hashKey(testClientKey),
		BudgetLimit: 10, BudgetUsed: 10, ResetPeriod: domain.ResetDaily,
		BudgetWindowStart: now.Add(-24 * time.Hour),
	}
	budgets.Sync([]domain.ClientKey{client})

	f := newFixture(fixtureOpts{client: client, budget: budgets})
	srv := f.server(t)
	resp := f.request(t, http.MethodGet, srv.URL+"/v1/models", nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200 after the daily budget window reset", resp.StatusCode)
	}
}

func TestProviderKeyQuotaGatesRequests(t *testing.T) {
	var calls atomic.Int64
	upstreamKey := key(1, 1, "upstream-key")
	upstreamKey.Quota = domain.QuotaRule{Requests: 1, Window: time.Hour}
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", newCountingUpstream(t, &calls))},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{upstreamKey},
	})
	srv := f.server(t)

	body := `{"model":"chat-model","messages":[]}`
	first := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(body), "application/json")
	readBody(t, first)
	if first.StatusCode != http.StatusOK {
		t.Fatalf("first status = %d, want 200", first.StatusCode)
	}
	second := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(body), "application/json")
	readBody(t, second)
	if second.StatusCode != http.StatusTooManyRequests {
		t.Errorf("second status = %d, want 429 after the provider key quota", second.StatusCode)
	}
	if calls.Load() != 1 {
		t.Errorf("upstream calls = %d, want 1", calls.Load())
	}
}

func TestProviderKeyQuotaWindowRecordsUsageTokens(t *testing.T) {
	var calls atomic.Int64
	upstreamKey := key(1, 1, "upstream-key")
	upstreamKey.Quota = domain.QuotaRule{Requests: 10, Tokens: 1000, Window: time.Hour}
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", newCountingUpstream(t, &calls))},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{upstreamKey},
	})
	srv := f.server(t)

	resp := f.request(t, "POST", srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"chat-model","messages":[]}`), "application/json")
	readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	snap, ok := f.quotas.Snapshot(1)
	if !ok {
		t.Fatal("quota snapshot missing")
	}
	if snap.RequestsInWindow != 1 || snap.TokensInWindow != 7 {
		t.Errorf("window = %d requests / %d tokens, want 1/7", snap.RequestsInWindow, snap.TokensInWindow)
	}
}

func TestPaidRequestChargesTheBudget(t *testing.T) {
	var calls atomic.Int64
	money, err := currency.New("USD", nil)
	if err != nil {
		t.Fatalf("currency: %v", err)
	}
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", newCountingUpstream(t, &calls))},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
		client:    domain.ClientKey{ID: 1, Name: "app", KeyHash: hashKey(testClientKey), BudgetLimit: 0.000005},
		money:     money,
	})
	srv := f.server(t)

	body := `{"model":"chat-model","messages":[{"role":"user","content":"hi"}]}`
	first := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(body), "application/json")
	readBody(t, first)
	if first.StatusCode != http.StatusOK {
		t.Fatalf("first status = %d, want 200", first.StatusCode)
	}

	second := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(body), "application/json")
	if second.StatusCode != http.StatusPaymentRequired {
		t.Errorf("second status = %d, want 402 after the budget was charged", second.StatusCode)
	}
}

func TestExhaustedBudgetIsRejected(t *testing.T) {
	f := newFixture(fixtureOpts{
		client: domain.ClientKey{ID: 1, Name: "app", KeyHash: hashKey(testClientKey), BudgetLimit: 10, BudgetUsed: 10},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodGet, srv.URL+"/v1/models", nil, "")
	if resp.StatusCode != http.StatusPaymentRequired {
		t.Errorf("status = %d, want 402", resp.StatusCode)
	}
}
