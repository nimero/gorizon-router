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
	"gorizon-router/internal/livetail"
)

func TestFallbackTriesTheSameProvidersNextModelAfterA5xx(t *testing.T) {
	var broken, healthy, other atomic.Int64
	shared := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), `"model-a"`) {
			broken.Add(1)
			http.Error(w, "boom", http.StatusBadGateway)
			return
		}
		healthy.Add(1)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[]}`)
	}))
	defer shared.Close()
	last := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		other.Add(1)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[]}`)
	}))
	defer last.Close()

	hub := livetail.NewHub()
	events, unsubscribe := hub.Subscribe()
	defer unsubscribe()
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", shared.URL), provider(2, "openai", last.URL)},
		models:    []domain.Model{model(1, 1, "model-a", 1), model(2, 1, "model-b", 1), model(3, 2, "model-c", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "key-1"), key(2, 2, "key-2")},
		combos: []domain.Combo{{
			ID: 1, Name: "smart", Strategy: domain.ComboFallback,
			Targets: []domain.ComboTarget{{Model: "model-a", Weight: 1}, {Model: "model-b", Weight: 1}, {Model: "model-c", Weight: 1}},
		}},
		live: hub,
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"smart"}`), "application/json")
	readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if broken.Load() != 1 || healthy.Load() != 1 || other.Load() != 0 {
		t.Fatalf("calls a=%d b=%d c=%d, want the second model of the same provider to answer",
			broken.Load(), healthy.Load(), other.Load())
	}

	select {
	case event := <-events:
		if !strings.Contains(event.FallbackTrail, "model-a: upstream answered 502") || strings.Contains(event.FallbackTrail, "boom") {
			t.Errorf("fallback trail = %q", event.FallbackTrail)
		}
		if event.ModelUsed != "model-b" {
			t.Errorf("model used = %q, want model-b", event.ModelUsed)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no log event")
	}
}
