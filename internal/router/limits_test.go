package router_test

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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
