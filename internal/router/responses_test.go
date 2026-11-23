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

func responsesProvider(id int64, protocol domain.APIProtocol, supports bool, baseURL string) domain.Provider {
	provider := provider(id, string(protocol), baseURL)
	provider.APIProtocol = protocol
	provider.SupportsResponses = supports
	return provider
}

func TestResponsesPassesThroughToNativeProvider(t *testing.T) {
	var path, body string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"resp_1","object":"response","status":"completed","model":"m",
			"output":[],"usage":{"input_tokens":3,"output_tokens":2,"total_tokens":5}}`)
	}))
	defer upstream.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{responsesProvider(1, domain.ProtocolOpenAI, true, upstream.URL)},
		models:    []domain.Model{model(1, 1, "public-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
	})
	srv := f.server(t)

	request := `{"model":"public-model","input":"hello"}`
	resp := f.request(t, http.MethodPost, srv.URL+"/v1/responses", strings.NewReader(request), "application/json")
	responseBody := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, responseBody)
	}
	if path != "/v1/responses" {
		t.Errorf("upstream path = %q, want /v1/responses", path)
	}
	if body != request {
		t.Errorf("native request changed: %s", body)
	}
	if !strings.Contains(responseBody, `"object":"response"`) {
		t.Errorf("response = %s", responseBody)
	}
}

func TestResponsesTranslatesToChatCompletions(t *testing.T) {
	var path, body string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"chatcmpl-1","object":"chat.completion","model":"m",
			"choices":[{"index":0,"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}],
			"usage":{"prompt_tokens":3,"completion_tokens":2}}`)
	}))
	defer upstream.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{responsesProvider(1, domain.ProtocolOpenAI, false, upstream.URL)},
		models:    []domain.Model{model(1, 1, "public-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/responses",
		strings.NewReader(`{"model":"public-model","instructions":"be brief","input":"hello"}`), "application/json")
	responseBody := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, responseBody)
	}
	if path != "/v1/chat/completions" {
		t.Errorf("upstream path = %q, want /v1/chat/completions", path)
	}
	for _, marker := range []string{`"messages"`, `"role":"system"`, `"content":"hello"`} {
		if !strings.Contains(body, marker) {
			t.Errorf("translated request missing %s: %s", marker, body)
		}
	}
	for _, marker := range []string{`"object":"response"`, `"type":"output_text"`, `"text":"hello"`, `"input_tokens":3`} {
		if !strings.Contains(responseBody, marker) {
			t.Errorf("translated response missing %s: %s", marker, responseBody)
		}
	}
}

func TestResponsesTranslatesToAnthropic(t *testing.T) {
	var path, body string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"msg_1","type":"message","role":"assistant","model":"m",
			"content":[{"type":"text","text":"hello"}],"stop_reason":"end_turn",
			"usage":{"input_tokens":3,"output_tokens":2}}`)
	}))
	defer upstream.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{responsesProvider(1, domain.ProtocolAnthropic, false, upstream.URL)},
		models:    []domain.Model{model(1, 1, "public-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/responses",
		strings.NewReader(`{"model":"public-model","input":"hello"}`), "application/json")
	responseBody := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, responseBody)
	}
	if path != "/v1/messages" {
		t.Errorf("upstream path = %q, want /v1/messages", path)
	}
	if !strings.Contains(body, `"max_tokens"`) || !strings.Contains(body, `"messages"`) {
		t.Errorf("anthropic request = %s", body)
	}
	if !strings.Contains(responseBody, `"text":"hello"`) || !strings.Contains(responseBody, `"object":"response"`) {
		t.Errorf("translated response = %s", responseBody)
	}
}

func TestResponsesStreamIsTranslated(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"id":"chatcmpl-1","choices":[{"index":0,"delta":{"role":"assistant","content":"hi"},"finish_reason":null}]}`+"\n\n")
		io.WriteString(w, `data: {"id":"chatcmpl-1","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":1}}`+"\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{responsesProvider(1, domain.ProtocolOpenAI, false, upstream.URL)},
		models:    []domain.Model{model(1, 1, "public-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/responses",
		strings.NewReader(`{"model":"public-model","input":"hello","stream":true}`), "application/json")
	responseBody := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, responseBody)
	}
	for _, marker := range []string{"event: response.created", "event: response.output_text.delta", `"delta":"hi"`, "event: response.completed"} {
		if !strings.Contains(responseBody, marker) {
			t.Errorf("stream missing %s: %s", marker, responseBody)
		}
	}
}

func TestResponsesRejectsStatefulRequestBeforeDispatch(t *testing.T) {
	var calls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
	}))
	defer upstream.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{responsesProvider(1, domain.ProtocolOpenAI, false, upstream.URL)},
		models:    []domain.Model{model(1, 1, "public-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/responses",
		strings.NewReader(`{"model":"public-model","input":"hello","previous_response_id":"resp_1"}`), "application/json")
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, "unsupported_for_provider") {
		t.Errorf("error = %s", body)
	}
	if calls.Load() != 0 {
		t.Errorf("upstream calls = %d, want none", calls.Load())
	}
}
