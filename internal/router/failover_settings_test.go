package router_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gorizon-router/internal/domain"
)

func TestComboRetriesAServerErrorOnTheSameStep(t *testing.T) {
	var calls atomic.Int64
	flaky := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "boom", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[]}`)
	}))
	defer flaky.Close()
	var spare atomic.Int64
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		spare.Add(1)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[]}`)
	}))
	defer other.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", flaky.URL), provider(2, "openai", other.URL)},
		models:    []domain.Model{model(1, 1, "main", 1), model(2, 2, "spare", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "key-1"), key(2, 2, "key-2")},
		combos: []domain.Combo{{
			ID: 1, Name: "smart", Strategy: domain.ComboFallback,
			Targets: []domain.ComboTarget{{Model: "main", Weight: 1}, {Model: "spare", Weight: 1}},
			Config:  domain.ComboConfig{Retries: 1},
		}},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"smart"}`), "application/json")
	readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if calls.Load() != 2 || spare.Load() != 0 {
		t.Errorf("main calls = %d spare calls = %d, want the retry to answer before any fallback", calls.Load(), spare.Load())
	}
}

func TestStepTimeoutOverridesTheRouterDefault(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "data: slow\n\n")
	}))
	defer slow.Close()
	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "data: fast\n\n")
	}))
	defer fast.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", slow.URL), provider(2, "openai", fast.URL)},
		models:    []domain.Model{model(1, 1, "thinker", 1), model(2, 2, "quick", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "key-1"), key(2, 2, "key-2")},
		combos: []domain.Combo{{
			ID: 1, Name: "smart", Strategy: domain.ComboFallback,
			Targets: []domain.ComboTarget{{Model: "thinker", Weight: 1, TimeoutSeconds: 2}, {Model: "quick", Weight: 1}},
		}},
		firstByte: 50 * time.Millisecond,
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"smart","stream":true}`), "application/json")
	body := readBody(t, resp)
	if !strings.Contains(body, "slow") {
		t.Fatalf("body = %q, want the slow step to keep its own, longer budget", body)
	}
}
