package router_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gorizon-router/internal/customroute"
	"gorizon-router/internal/domain"
)

func silentUpstream(t *testing.T) string {
	t.Helper()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	t.Cleanup(func() {
		close(release)
		srv.Close()
	})
	return srv.URL
}

func TestNonStreamingUpstreamHasATotalDeadline(t *testing.T) {
	f := newFixture(fixtureOpts{
		providers:       []domain.Provider{provider(1, "openai", silentUpstream(t))},
		models:          []domain.Model{model(1, 1, "chat-model", 1)},
		keys:            []domain.ProviderKey{key(1, 1, "upstream-key")},
		upstreamTimeout: 150 * time.Millisecond,
	})
	srv := f.server(t)

	start := time.Now()
	resp := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(`{"model":"chat-model","messages":[]}`), "application/json")
	body := readBody(t, resp)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("request returned after %v, want the 150ms deadline to bound it", elapsed)
	}
	if resp.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("status = %d body = %s, want 504", resp.StatusCode, body)
	}
}

func TestStreamingRequestTimesOutBeforeHeadersAndFailsOver(t *testing.T) {
	var secondCalls atomic.Int64
	second := newCountingUpstream(t, &secondCalls)
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{
			provider(1, "openai", silentUpstream(t)),
			provider(2, "openai", second),
		},
		models: []domain.Model{
			model(1, 1, "first", 1),
			model(2, 2, "second", 1),
		},
		keys: []domain.ProviderKey{
			key(1, 1, "upstream-key-1"),
			key(2, 2, "upstream-key-2"),
		},
		combos: []domain.Combo{{
			ID: 1, Name: "combo", Strategy: domain.ComboFallback,
			Targets: []domain.ComboTarget{{Model: "first", Weight: 1}, {Model: "second", Weight: 1}},
		}},
		firstByte:     150 * time.Millisecond,
		headerTimeout: 5 * time.Second,
	})
	srv := f.server(t)

	start := time.Now()
	resp := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(`{"model":"combo","stream":true,"messages":[]}`), "application/json")
	body := readBody(t, resp)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("failover took %v, want the first-byte budget to bound it", elapsed)
	}
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "resp-1") {
		t.Fatalf("status = %d body = %q, want the second provider's response", resp.StatusCode, body)
	}
	if secondCalls.Load() != 1 {
		t.Errorf("second provider calls = %d, want 1", secondCalls.Load())
	}
}

func TestNonStreamingComboFailsOverOnHeaderTimeout(t *testing.T) {
	var secondCalls atomic.Int64
	second := newCountingUpstream(t, &secondCalls)
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{
			provider(1, "openai", silentUpstream(t)),
			provider(2, "openai", second),
		},
		models: []domain.Model{
			model(1, 1, "first", 1),
			model(2, 2, "second", 1),
		},
		keys: []domain.ProviderKey{
			key(1, 1, "upstream-key-1"),
			key(2, 2, "upstream-key-2"),
		},
		combos: []domain.Combo{{
			ID: 1, Name: "combo", Strategy: domain.ComboFallback,
			Targets: []domain.ComboTarget{{Model: "first", Weight: 1}, {Model: "second", Weight: 1}},
		}},
		headerTimeout:   150 * time.Millisecond,
		upstreamTimeout: 5 * time.Second,
	})
	srv := f.server(t)

	start := time.Now()
	resp := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(`{"model":"combo","messages":[]}`), "application/json")
	body := readBody(t, resp)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("failover took %v, want the header deadline to bound it", elapsed)
	}
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "resp-1") {
		t.Fatalf("status = %d body = %q, want the second provider's response", resp.StatusCode, body)
	}
	if secondCalls.Load() != 1 {
		t.Errorf("second provider calls = %d, want 1", secondCalls.Load())
	}
}

func TestStreamingBodyIsCancelledWhenItStalls(t *testing.T) {
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("data: first\n\n"))
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		<-release
	}))
	t.Cleanup(func() {
		close(release)
		upstream.Close()
	})

	f := newFixture(fixtureOpts{
		providers:  []domain.Provider{provider(1, "openai", upstream.URL)},
		models:     []domain.Model{model(1, 1, "chat-model", 1)},
		keys:       []domain.ProviderKey{key(1, 1, "upstream-key")},
		firstByte:  2 * time.Second,
		streamIdle: 150 * time.Millisecond,
	})
	srv := f.server(t)

	req, err := newAuthedRequest("POST", srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"chat-model","stream":true,"messages":[]}`))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	client := &http.Client{Timeout: 3 * time.Second}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	body, _ := readBodyE(resp)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("stalled stream closed after %v, want the idle timeout to bound it", elapsed)
	}
	if !strings.Contains(body, "data: first") {
		t.Errorf("body = %q, want the first event before the stall", body)
	}
}

func readBodyE(resp *http.Response) (string, error) {
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return string(body), err
}

func TestCustomUpstreamHasAHeaderDeadline(t *testing.T) {
	routes := customroute.NewRegistry()
	routes.Sync([]customroute.Route{{Prefix: "/custom/stalled", ProviderID: 1}})
	f := newFixture(fixtureOpts{
		providers:     []domain.Provider{provider(1, "openai", silentUpstream(t))},
		models:        []domain.Model{model(1, 1, "chat-model", 1)},
		keys:          []domain.ProviderKey{key(1, 1, "upstream-key")},
		routes:        routes,
		headerTimeout: 150 * time.Millisecond,
	})
	srv := f.server(t)

	start := time.Now()
	resp := f.request(t, "GET", srv.URL+"/custom/stalled/v1/models", nil, "")
	body := readBody(t, resp)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("custom request returned after %v, want the header deadline to bound it", elapsed)
	}
	if resp.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("status = %d body = %s, want 504", resp.StatusCode, body)
	}
}
