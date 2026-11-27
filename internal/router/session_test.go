package router_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"gorizon-router/internal/domain"
)

func sessionUpstream(t *testing.T, seen *[]string, mu *sync.Mutex) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		*seen = append(*seen, r.Header.Get("X-Opencode-Session"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSessionHeaderIsStablePerConversation(t *testing.T) {
	var (
		seen []string
		mu   sync.Mutex
	)
	p := provider(1, "openai", sessionUpstream(t, &seen, &mu).URL)
	p.Compat = domain.CompatConfig{SessionHeader: "x-opencode-session"}
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{p},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "key-1")},
	})
	srv := f.server(t)

	send := func(body string, extra map[string]string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/v1/chat/completions", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+testClientKey)
		for k, v := range extra {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if got := readBody(t, resp); resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d body = %q", resp.StatusCode, got)
		}
	}

	send(`{"model":"chat-model","messages":[{"role":"system","content":"be brief"},{"role":"user","content":"plan a trip"}]}`, nil)
	send(`{"model":"chat-model","messages":[{"role":"system","content":"be brief"},{"role":"user","content":"plan a trip"},{"role":"assistant","content":"where to?"},{"role":"user","content":"Rome"}]}`, nil)
	send(`{"model":"chat-model","messages":[{"role":"system","content":"be brief"},{"role":"user","content":"write a poem"}]}`, nil)
	send(`{"model":"chat-model","messages":[{"role":"user","content":"plan a trip"}]}`, map[string]string{"x-opencode-session": "client-chosen"})

	if len(seen) != 4 {
		t.Fatalf("upstream saw %d requests, want 4", len(seen))
	}
	if seen[0] == "" || !strings.HasPrefix(seen[0], "gzr-") {
		t.Fatalf("first session = %q, want a generated id", seen[0])
	}
	if seen[1] != seen[0] {
		t.Errorf("continued conversation got %q, want the same session %q", seen[1], seen[0])
	}
	if seen[2] == seen[0] {
		t.Errorf("a different conversation reused session %q", seen[2])
	}
	if seen[3] != "client-chosen" {
		t.Errorf("client session = %q, want the client's own value", seen[3])
	}
}

func TestSessionHeaderIsNotAddedWithoutTheCompatField(t *testing.T) {
	var (
		seen []string
		mu   sync.Mutex
	)
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", sessionUpstream(t, &seen, &mu).URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "key-1")},
	})
	srv := f.server(t)
	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"chat-model","messages":[{"role":"user","content":"hi"}]}`), "application/json")
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %q", resp.StatusCode, body)
	}
	if len(seen) != 1 || seen[0] != "" {
		t.Errorf("upstream saw session %q, want none", seen)
	}
}
