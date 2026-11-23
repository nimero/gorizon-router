package router_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gorizon-router/internal/breaker"
	"gorizon-router/internal/domain"
)

type breakerClock struct {
	mu  sync.Mutex
	now time.Time
}

func newBreakerClock() *breakerClock {
	return &breakerClock{now: time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)}
}

func (c *breakerClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *breakerClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func breakerFixture(t *testing.T, handler http.HandlerFunc, clock *breakerClock) (*fixture, *httptest.Server) {
	t.Helper()
	upstream := httptest.NewServer(handler)
	t.Cleanup(upstream.Close)
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
		breaker: breaker.New(breaker.Config{
			Failures: 2,
			Window:   time.Minute,
			Base:     30 * time.Second,
			Max:      10 * time.Minute,
		}, clock.Now),
	})
	return f, f.server(t)
}

func chatRequest(t *testing.T, f *fixture, srv *httptest.Server) *http.Response {
	t.Helper()
	return f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"chat-model","messages":[]}`), "application/json")
}

func TestBreakerTripsAndGrowsThePenalty(t *testing.T) {
	clock := newBreakerClock()
	var calls atomic.Int64
	f, srv := breakerFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}, clock)

	for i := 0; i < 2; i++ {
		resp := chatRequest(t, f, srv)
		readBody(t, resp)
		if resp.StatusCode != http.StatusBadGateway {
			t.Fatalf("failure %d status = %d, want 502", i+1, resp.StatusCode)
		}
	}
	resp := chatRequest(t, f, srv)
	readBody(t, resp)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("open breaker status = %d, want 503", resp.StatusCode)
	}
	if got := resp.Header.Get("Retry-After"); got != "30" {
		t.Errorf("Retry-After = %q, want 30", got)
	}
	if calls.Load() != 2 {
		t.Errorf("upstream calls = %d, want 2", calls.Load())
	}

	clock.Advance(31 * time.Second)
	resp = chatRequest(t, f, srv)
	readBody(t, resp)
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("probe status = %d, want 502", resp.StatusCode)
	}
	resp = chatRequest(t, f, srv)
	readBody(t, resp)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("second open status = %d, want 503", resp.StatusCode)
	}
	if got := resp.Header.Get("Retry-After"); got != "60" {
		t.Errorf("second Retry-After = %q, want 60", got)
	}
}

func TestBreakerIgnores4xxAndResetsAfterSuccess(t *testing.T) {
	clock := newBreakerClock()
	var calls atomic.Int64
	var status atomic.Int64
	status.Store(http.StatusBadRequest)
	f, srv := breakerFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(int(status.Load()))
	}, clock)

	for i := 0; i < 3; i++ {
		resp := chatRequest(t, f, srv)
		readBody(t, resp)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("4xx status = %d", resp.StatusCode)
		}
	}
	if calls.Load() != 3 {
		t.Errorf("upstream calls after 4xx = %d, want 3", calls.Load())
	}

	status.Store(http.StatusInternalServerError)
	for i := 0; i < 2; i++ {
		resp := chatRequest(t, f, srv)
		readBody(t, resp)
	}
	clock.Advance(31 * time.Second)
	status.Store(http.StatusOK)
	resp := chatRequest(t, f, srv)
	readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("probe status = %d", resp.StatusCode)
	}
	status.Store(http.StatusInternalServerError)
	resp = chatRequest(t, f, srv)
	readBody(t, resp)
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("post-recovery failure status = %d, want 502", resp.StatusCode)
	}
	if snapshot := f.breaker.Snapshot(1); snapshot.State != breaker.StateClosed {
		t.Errorf("breaker = %s after a success reset, want closed", snapshot.State)
	}
}
