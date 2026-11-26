package router_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gorizon-router/internal/domain"
)

// An upstream that dies mid-stream leaves the client holding a 200 and half a
// sentence. The translated stream must say so and close with [DONE].
func TestInterruptedTranslatedStreamEmitsAnErrorAndDone(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Content-Length", "4096")
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "event: message_start\n")
		io.WriteString(w, `data: {"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"m","content":[],"usage":{"input_tokens":3,"output_tokens":0}}}`+"\n\n")
		io.WriteString(w, "event: content_block_delta\n")
		io.WriteString(w, `data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hi"}}`+"\n\n")
		// The handler returns well short of the promised Content-Length.
	}))
	defer upstream.Close()

	anthropic := provider(1, "anthropic", upstream.URL)
	anthropic.APIProtocol = domain.ProtocolAnthropic
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{anthropic},
		models:    []domain.Model{model(1, 1, "public-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"public-model","stream":true,"messages":[{"role":"user","content":"hi"}]}`),
		"application/json")
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, `"error"`) {
		t.Errorf("body = %q, want an error frame after the upstream died", body)
	}
	if !strings.Contains(body, "data: [DONE]") {
		t.Errorf("body = %q, want the stream closed with [DONE]", body)
	}
}
