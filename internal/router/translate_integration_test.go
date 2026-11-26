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

func TestAnthropicClientReachesOpenAIProvider(t *testing.T) {
	var gotPath, gotAuth, gotVersion, gotBody string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotVersion = r.Header.Get("Anthropic-Version")
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"chatcmpl-1","object":"chat.completion","model":"m",
			"choices":[{"index":0,"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}],
			"usage":{"prompt_tokens":4,"completion_tokens":2,"total_tokens":6}}`))
	}))
	defer upstream.Close()

	openai := provider(1, "openai", upstream.URL)
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{openai},
		models:    []domain.Model{model(1, 1, "public-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
	})
	srv := f.server(t)

	body := `{"model":"public-model","max_tokens":100,"messages":[
		{"role":"user","content":"weather?"}
	],"tools":[{"name":"get_weather","description":"city weather","input_schema":{"type":"object"}}]}`
	resp := f.request(t, http.MethodPost, srv.URL+"/v1/messages", strings.NewReader(body), "application/json")
	responseBody := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, responseBody)
	}
	if gotPath != "/v1/chat/completions" {
		t.Errorf("upstream path = %q, want /v1/chat/completions", gotPath)
	}
	if gotAuth != "Bearer upstream-key" {
		t.Errorf("upstream authorization = %q", gotAuth)
	}
	if gotVersion != "" {
		t.Errorf("anthropic-version leaked to an openai upstream: %q", gotVersion)
	}
	for _, marker := range []string{`"messages"`, `"max_tokens":100`, `"tools"`, `"parameters"`} {
		if !strings.Contains(gotBody, marker) {
			t.Errorf("translated request missing %s: %s", marker, gotBody)
		}
	}
	var payload struct {
		Type    string `json:"type"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Usage struct {
			InputTokens  int64 `json:"input_tokens"`
			OutputTokens int64 `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal([]byte(responseBody), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Type != "message" || len(payload.Content) != 1 || payload.Content[0].Text != "hello" {
		t.Errorf("translated response = %+v", payload)
	}
	if payload.Usage.InputTokens != 4 || payload.Usage.OutputTokens != 2 {
		t.Errorf("usage = %+v", payload.Usage)
	}
}

func TestOpenAIStreamReachesAnthropicProvider(t *testing.T) {
	var gotPath, gotAPIKey, gotVersion string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAPIKey = r.Header.Get("x-api-key")
		gotVersion = r.Header.Get("Anthropic-Version")
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "event: message_start\n")
		io.WriteString(w, `data: {"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"m","content":[],"usage":{"input_tokens":3,"output_tokens":0}}}`+"\n\n")
		io.WriteString(w, "event: content_block_start\n")
		io.WriteString(w, `data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`+"\n\n")
		io.WriteString(w, "event: content_block_delta\n")
		io.WriteString(w, `data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hi"}}`+"\n\n")
		io.WriteString(w, "event: message_delta\n")
		io.WriteString(w, `data: {"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":1}}`+"\n\n")
		io.WriteString(w, "event: message_stop\n")
		io.WriteString(w, `data: {"type":"message_stop"}`+"\n\n")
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

	body := `{"model":"public-model","stream":true,"stream_options":{"include_usage":true},
		"messages":[{"role":"user","content":"hi"}]}`
	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions", strings.NewReader(body), "application/json")
	responseBody := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, responseBody)
	}
	if gotPath != "/v1/messages" {
		t.Errorf("upstream path = %q, want /v1/messages", gotPath)
	}
	if gotAPIKey != "upstream-key" {
		t.Errorf("upstream x-api-key = %q", gotAPIKey)
	}
	if gotVersion != "2023-06-01" {
		t.Errorf("anthropic-version = %q, want 2023-06-01", gotVersion)
	}
	for _, marker := range []string{`"role":"assistant"`, `"content":"hi"`, `"finish_reason":"stop"`, "data: [DONE]"} {
		if !strings.Contains(responseBody, marker) {
			t.Errorf("translated stream missing %s: %s", marker, responseBody)
		}
	}
}

func TestTranslatedUpstreamErrorKeepsTheClientShape(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"type":"error","error":{"type":"invalid_request_error","message":"bad field"}}`)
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
		strings.NewReader(`{"model":"public-model","messages":[{"role":"user","content":"hi"}]}`), "application/json")
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	var payload struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if payload.Error.Message != "bad field" {
		t.Errorf("error = %s", body)
	}
}

func TestAnthropicModelsShape(t *testing.T) {
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", "https://unused")},
		models:    []domain.Model{model(1, 1, "public-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
	})
	srv := f.server(t)

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/v1/models", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+testClientKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()
	body := readBody(t, resp)
	var payload struct {
		Data []struct {
			Type string `json:"type"`
			ID   string `json:"id"`
		} `json:"data"`
		HasMore bool `json:"has_more"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("decode models: %v", err)
	}
	if len(payload.Data) != 1 || payload.Data[0].Type != "model" || payload.Data[0].ID != "public-model" {
		t.Errorf("models = %s", body)
	}
	if payload.HasMore {
		t.Errorf("has_more = true")
	}
}

func TestTranslatedStreamDoesNotLeakTheFirstChunk(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "event: message_start\n")
		io.WriteString(w, `data: {"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"m","content":[],"usage":{"input_tokens":3,"output_tokens":0}}}`+"\n\n")
		io.WriteString(w, "event: content_block_start\n")
		io.WriteString(w, `data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`+"\n\n")
		io.WriteString(w, "event: content_block_delta\n")
		io.WriteString(w, `data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hi"}}`+"\n\n")
		io.WriteString(w, "event: message_delta\n")
		io.WriteString(w, `data: {"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":1}}`+"\n\n")
		io.WriteString(w, "event: message_stop\n")
		io.WriteString(w, `data: {"type":"message_stop"}`+"\n\n")
	}))
	defer upstream.Close()
	fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: {\"id\":\"x\",\"object\":\"chat.completion.chunk\",\"choices\":[]}\n\n")
	}))
	defer fallback.Close()

	anthropic := provider(1, "anthropic", upstream.URL)
	anthropic.APIProtocol = domain.ProtocolAnthropic
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{anthropic, provider(2, "openai", fallback.URL)},
		models:    []domain.Model{model(1, 1, "anthropic-model", 1), model(2, 2, "openai-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "anthropic-key"), key(2, 2, "openai-key")},
		combos: []domain.Combo{{
			ID: 1, Name: "combo", Strategy: domain.ComboFallback,
			Targets: []domain.ComboTarget{{Model: "anthropic-model", Weight: 1}, {Model: "openai-model", Weight: 1}},
		}},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"combo","stream":true,"messages":[{"role":"user","content":"hi"}]}`), "application/json")
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if strings.Contains(body, "message_start") {
		t.Fatalf("the client received a raw Anthropic frame before the translated ones: %s", body)
	}
	for _, frame := range strings.Split(body, "\n\n") {
		payload := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(frame), "data:"))
		if payload == "" || payload == "[DONE]" {
			continue
		}
		var chunk struct {
			Object string `json:"object"`
		}
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			t.Fatalf("frame %q is not JSON: %v", payload, err)
		}
		if chunk.Object != "chat.completion.chunk" {
			t.Fatalf("frame %q is not an OpenAI chunk", payload)
		}
	}
}
