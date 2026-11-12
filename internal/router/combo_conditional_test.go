package router_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"gorizon-router/internal/domain"
)

func countingTarget(t *testing.T, name string, calls *atomic.Int64) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Write([]byte(`{"from":"` + name + `"}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestConditionalComboRoutesLongContext(t *testing.T) {
	var shortCalls, longCalls atomic.Int64
	short := countingTarget(t, "short", &shortCalls)
	long := countingTarget(t, "long", &longCalls)

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", short.URL), provider(2, "openai", long.URL)},
		models:    []domain.Model{model(1, 1, "short-model", 1), model(2, 2, "long-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "key-1"), key(2, 2, "key-2")},
		combos: []domain.Combo{{
			ID: 1, Name: "cond", Strategy: domain.ComboConditional,
			Targets: []domain.ComboTarget{{Model: "short-model", Weight: 1}, {Model: "long-model", Weight: 1}},
			Config:  domain.ComboConfig{ContextThreshold: 10, LongContextModel: "long-model"},
		}},
	})
	srv := f.server(t)

	shortBody := `{"model":"cond","messages":[]}`
	resp := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(shortBody), "application/json")
	readBody(t, resp)
	if shortCalls.Load() != 1 || longCalls.Load() != 0 {
		t.Fatalf("short body calls = %d/%d, want the short target", shortCalls.Load(), longCalls.Load())
	}

	longBody := `{"model":"cond","messages":[{"role":"user","content":"` + strings.Repeat("x", 200) + `"}]}`
	resp = f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(longBody), "application/json")
	readBody(t, resp)
	if longCalls.Load() != 1 {
		t.Errorf("long context calls = %d, want the long target", longCalls.Load())
	}
}

func TestConditionalComboRoutesImages(t *testing.T) {
	var textCalls, visionCalls atomic.Int64
	text := countingTarget(t, "text", &textCalls)
	vision := countingTarget(t, "vision", &visionCalls)

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", text.URL), provider(2, "openai", vision.URL)},
		models:    []domain.Model{model(1, 1, "text-model", 1), model(2, 2, "vision-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "key-1"), key(2, 2, "key-2")},
		combos: []domain.Combo{{
			ID: 1, Name: "cond", Strategy: domain.ComboConditional,
			Targets: []domain.ComboTarget{{Model: "text-model", Weight: 1}, {Model: "vision-model", Weight: 1}},
			Config:  domain.ComboConfig{ContextThreshold: 1_000_000, ImageModel: "vision-model"},
		}},
	})
	srv := f.server(t)

	body := `{"model":"cond","messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"https://cdn/x.png"}},{"type":"text","text":"what is this"}]}]}`
	resp := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(body), "application/json")
	readBody(t, resp)

	if visionCalls.Load() != 1 || textCalls.Load() != 0 {
		t.Errorf("calls text=%d vision=%d, want the vision target", textCalls.Load(), visionCalls.Load())
	}
}
