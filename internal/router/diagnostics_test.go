package router_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"gorizon-router/internal/domain"
)

func TestRequestIDIsEchoedAndNotForwarded(t *testing.T) {
	var upstreamID string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamID = r.Header.Get("X-Request-Id")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-Id", "spoofed")
		io.WriteString(w, `{"id":"x","usage":{"prompt_tokens":1,"completion_tokens":1}}`)
	}))
	defer upstream.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
	})
	srv := f.server(t)

	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"chat-model","messages":[]}`))
	req.Header.Set("Authorization", "Bearer "+testClientKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Request-Id", "trace-abc.123")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	readBody(t, resp)
	if got := resp.Header.Get("X-Request-Id"); got != "trace-abc.123" {
		t.Errorf("response request id = %q", got)
	}
	if upstreamID != "" {
		t.Errorf("request id leaked upstream: %q", upstreamID)
	}

	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"chat-model","messages":[]}`))
	req.Header.Set("Authorization", "Bearer "+testClientKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Request-Id", "bad id with spaces")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("invalid id request: %v", err)
	}
	readBody(t, resp)
	got := resp.Header.Get("X-Request-Id")
	if got == "bad id with spaces" || len(got) != 26 {
		t.Errorf("invalid request id was not replaced: %q", got)
	}
}

func TestDiagnosticHeaders(t *testing.T) {
	var calls atomic.Int64
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", newCountingUpstream(t, &calls))},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"chat-model","messages":[]}`), "application/json")
	readBody(t, resp)
	if got := resp.Header.Get("X-Gorizon-Provider"); got != "p1" {
		t.Errorf("provider header = %q", got)
	}
	if got := resp.Header.Get("X-Gorizon-Key-Id"); got != "1" {
		t.Errorf("key id header = %q", got)
	}
	if got := resp.Header.Get("X-Gorizon-Attempts"); got != "1" {
		t.Errorf("attempts header = %q", got)
	}
	if got := resp.Header.Get("X-Gorizon-Cache"); got != "miss" {
		t.Errorf("cache header = %q", got)
	}
	if got := resp.Header.Get("X-Gorizon-Cost"); got != "0.000000" {
		t.Errorf("cost header = %q", got)
	}
}

func TestDiagnosticHeadersCanBeDisabled(t *testing.T) {
	var calls atomic.Int64
	f := newFixture(fixtureOpts{
		providers:          []domain.Provider{provider(1, "openai", newCountingUpstream(t, &calls))},
		models:             []domain.Model{model(1, 1, "chat-model", 1)},
		keys:               []domain.ProviderKey{key(1, 1, "upstream-key")},
		disableDiagnostics: true,
	})
	srv := f.server(t)
	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"chat-model","messages":[]}`), "application/json")
	readBody(t, resp)
	if got := resp.Header.Get("X-Gorizon-Provider"); got != "" {
		t.Errorf("diagnostics were not disabled: %q", got)
	}
}

func TestDiagnosticCostTrailerForStream(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"hi"}}]}`+"\n\n")
		io.WriteString(w, `data: {"choices":[{"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":1}}`+"\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
	})
	srv := f.server(t)
	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"chat-model","stream":true,"messages":[]}`), "application/json")
	readBody(t, resp)
	if got := resp.Trailer.Get("X-Gorizon-Cost"); got != "0.000000" {
		t.Errorf("cost trailer = %q headers=%v trailer=%v", got, resp.Header, resp.Trailer)
	}
}
