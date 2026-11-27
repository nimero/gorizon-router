package router_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"gorizon-router/internal/domain"
)

type seenBodies struct {
	mu     sync.Mutex
	models []string
	raw    []string
}

func (s *seenBodies) upstream(t *testing.T, status int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read upstream body: %v", err)
		}
		var payload struct {
			Model string `json:"model"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			t.Errorf("decode upstream body %q: %v", data, err)
		}
		s.mu.Lock()
		s.models = append(s.models, payload.Model)
		s.raw = append(s.raw, string(data))
		s.mu.Unlock()
		if status != http.StatusOK {
			http.Error(w, "boom", status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}]}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestComboSendsEachTargetItsOwnUpstreamModel(t *testing.T) {
	var bad, good seenBodies
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{
			provider(1, "openai", bad.upstream(t, http.StatusBadGateway).URL),
			provider(2, "openai", good.upstream(t, http.StatusOK).URL),
		},
		models: []domain.Model{model(1, 1, "vendor/bad-v1", 1), model(2, 2, "vendor/good-v2", 1)},
		keys:   []domain.ProviderKey{key(1, 1, "key-1"), key(2, 2, "key-2")},
		combos: []domain.Combo{{
			ID: 1, Name: "smart-combo", Strategy: domain.ComboFallback,
			Targets: []domain.ComboTarget{{Model: "vendor/bad-v1", Weight: 1}, {Model: "vendor/good-v2", Weight: 1}},
		}},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"smart-combo","messages":[{"role":"user","content":"hi"}],"max_tokens":8}`), "application/json")
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %q, want 200", resp.StatusCode, body)
	}
	if len(bad.models) != 1 || bad.models[0] != "vendor/bad-v1" {
		t.Errorf("first target saw models %q, want [vendor/bad-v1]", bad.models)
	}
	if len(good.models) != 1 || good.models[0] != "vendor/good-v2" {
		t.Errorf("fallback target saw models %q, want [vendor/good-v2]", good.models)
	}
	if len(good.raw) == 1 && (!strings.Contains(good.raw[0], `"max_tokens":8`) || !strings.Contains(good.raw[0], `"content":"hi"`)) {
		t.Errorf("fallback body %q lost request fields", good.raw[0])
	}
}

func TestAliasSendsTheUpstreamModelID(t *testing.T) {
	var seen seenBodies
	aliased := model(1, 1, "deepseek-ai/DeepSeek-V4.1-Flash", 1)
	aliased.Alias = "flash"
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", seen.upstream(t, http.StatusOK).URL)},
		models:    []domain.Model{aliased},
		keys:      []domain.ProviderKey{key(1, 1, "key-1")},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"flash","messages":[{"role":"user","content":"hi"}]}`), "application/json")
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %q, want 200", resp.StatusCode, body)
	}
	if len(seen.models) != 1 || seen.models[0] != "deepseek-ai/DeepSeek-V4.1-Flash" {
		t.Errorf("upstream saw models %q, want the upstream model id", seen.models)
	}
}

func TestDirectModelBodyPassesThroughUnchanged(t *testing.T) {
	var seen seenBodies
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", seen.upstream(t, http.StatusOK).URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "key-1")},
	})
	srv := f.server(t)

	sent := `{"model":"chat-model",  "temperature":0.70,"messages":[]}`
	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions", strings.NewReader(sent), "application/json")
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %q, want 200", resp.StatusCode, body)
	}
	if len(seen.raw) != 1 || seen.raw[0] != sent {
		t.Errorf("upstream body = %q, want the client bytes %q", seen.raw, sent)
	}
}
