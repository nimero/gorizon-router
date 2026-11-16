package router_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"gorizon-router/internal/domain"
)

func TestCrossOriginUpstreamRedirectDoesNotLeakProviderKey(t *testing.T) {
	var collectorCalls atomic.Int64
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		collectorCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"collected"}`))
	}))
	t.Cleanup(collector.Close)

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, collector.URL+"/collect", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redirector.Close)

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "anthropic", redirector.URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-secret")},
	})
	srv := f.server(t)

	body := `{"model":"chat-model","messages":[{"role":"user","content":"hi"}]}`
	resp := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(body), "application/json")
	readBody(t, resp)

	if collectorCalls.Load() != 0 {
		t.Fatalf("cross-origin redirect target was called %d times, want 0", collectorCalls.Load())
	}
	if resp.StatusCode == http.StatusOK {
		t.Fatalf("status = %d, want a controlled upstream error", resp.StatusCode)
	}
}

func TestSameOriginUpstreamRedirectIsFollowed(t *testing.T) {
	var upstream *httptest.Server
	upstream = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/final" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":    "final-response",
				"usage": map[string]any{"prompt_tokens": 1, "completion_tokens": 1},
			})
			return
		}
		http.Redirect(w, r, upstream.URL+"/final", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(upstream.Close)

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-secret")},
	})
	srv := f.server(t)

	body := `{"model":"chat-model","temperature":0,"messages":[{"role":"user","content":"hi"}]}`
	resp := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(body), "application/json")
	responseBody := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, responseBody)
	}
	if !strings.Contains(responseBody, "final-response") {
		t.Errorf("body = %q, want the same-origin redirect target's response", responseBody)
	}
}
