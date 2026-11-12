package router_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gorizon-router/internal/domain"
)

func TestCompressionShrinksTheUpstreamPrompt(t *testing.T) {
	var received []map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload struct {
			Messages []map[string]any `json:"messages"`
		}
		json.Unmarshal(body, &payload)
		received = payload.Messages
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
		client: domain.ClientKey{
			ID: 1, Name: "app", KeyHash: hashKey(testClientKey),
			Compression: domain.CompressionConfig{MaxTokens: 100, KeepLast: 2},
		},
	})
	srv := f.server(t)

	body := `{"model":"chat-model","messages":[{"role":"system","content":"rules"},` +
		`{"role":"user","content":"` + strings.Repeat("a", 400) + `"},` +
		`{"role":"user","content":"` + strings.Repeat("b", 400) + `"},` +
		`{"role":"user","content":"last-1"},` +
		`{"role":"user","content":"last-2"}]}`
	resp := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(body), "application/json")
	readBody(t, resp)

	if len(received) != 3 {
		t.Fatalf("upstream messages = %d, want system + two recent", len(received))
	}
	if received[0]["role"] != "system" {
		t.Errorf("first upstream message = %v, want the system prompt", received[0]["role"])
	}
	if received[2]["content"] != "last-2" {
		t.Errorf("last upstream message = %v, want last-2", received[2]["content"])
	}
}
