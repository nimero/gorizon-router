package router_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"gorizon-router/internal/domain"
)

func TestMetricsExposeRequestCounters(t *testing.T) {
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

	scrape, err := http.Get(srv.URL + "/metrics")
	if err != nil {
		t.Fatalf("metrics: %v", err)
	}
	body := readBody(t, scrape)
	if scrape.StatusCode != http.StatusOK {
		t.Fatalf("metrics status = %d", scrape.StatusCode)
	}
	for _, want := range []string{
		`gorizon_requests_total{provider="1",modality="chat",status_class="2xx"} 1`,
		`gorizon_tokens_total{provider="1",direction="prompt"}`,
		`gorizon_breaker_state{provider="1"} 0`,
		`gorizon_provider_keys{provider="1",status="active"} 1`,
		`gorizon_inflight_requests 0`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics missing %q\n%s", want, body)
		}
	}
}

func TestMetricsRejectNonLoopbackWithoutToken(t *testing.T) {
	f := newFixture(fixtureOpts{providers: []domain.Provider{provider(1, "openai", "https://unused")}})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	request.RemoteAddr = "203.0.113.9:5555"
	f.handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("remote scrape = %d, want 403", recorder.Code)
	}

	request = httptest.NewRequest(http.MethodGet, "/metrics", nil)
	request.RemoteAddr = "127.0.0.1:5555"
	recorder = httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("loopback scrape = %d, want 200", recorder.Code)
	}
}

func TestMetricsTokenGuardsEveryScrape(t *testing.T) {
	f := newFixture(fixtureOpts{
		providers:    []domain.Provider{provider(1, "openai", "https://unused")},
		metricsToken: "scrape-secret",
	})
	request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	request.RemoteAddr = "127.0.0.1:5555"
	recorder := httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("scrape without token = %d, want 403", recorder.Code)
	}

	request = httptest.NewRequest(http.MethodGet, "/metrics", nil)
	request.RemoteAddr = "127.0.0.1:5555"
	request.Header.Set("Authorization", "Bearer scrape-secret")
	recorder = httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("scrape with token = %d, want 200", recorder.Code)
	}
}
