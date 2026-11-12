package router_test

import (
	"net/http"
	"testing"
	"time"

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
