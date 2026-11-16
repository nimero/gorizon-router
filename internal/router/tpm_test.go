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
	"gorizon-router/internal/ratelimit"
)

func TestNonCacheableResponsesCountTowardTPM(t *testing.T) {
	var calls atomic.Int64
	limits := ratelimit.NewRegistry(time.Now)
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", newCountingUpstream(t, &calls))},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
		client:    domain.ClientKey{ID: 1, Name: "app", KeyHash: hashKey(testClientKey), TPMLimit: 10},
		limits:    limits,
	})
	srv := f.server(t)

	body := `{"model":"chat-model","temperature":1,"messages":[]}`
	for i := 0; i < 2; i++ {
		resp := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(body), "application/json")
		readBody(t, resp)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d = %d, want 200", i+1, resp.StatusCode)
		}
	}
	third := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(body), "application/json")
	if third.StatusCode != http.StatusTooManyRequests {
		t.Errorf("third request = %d, want 429 after 14 tokens", third.StatusCode)
	}
}

func TestStreamingResponsesCountTowardTPM(t *testing.T) {
	var calls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"usage\":{\"prompt_tokens\":4,\"completion_tokens\":3}}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(upstream.Close)

	limits := ratelimit.NewRegistry(time.Now)
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
		client:    domain.ClientKey{ID: 1, Name: "app", KeyHash: hashKey(testClientKey), TPMLimit: 10},
		limits:    limits,
	})
	srv := f.server(t)

	body := `{"model":"chat-model","stream":true,"messages":[]}`
	for i := 0; i < 2; i++ {
		resp := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(body), "application/json")
		readBody(t, resp)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("stream %d = %d, want 200", i+1, resp.StatusCode)
		}
	}
	third := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(body), "application/json")
	if third.StatusCode != http.StatusTooManyRequests {
		t.Errorf("third stream = %d, want 429 after 14 tokens", third.StatusCode)
	}
}
