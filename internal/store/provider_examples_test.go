package store_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/endpoint"
)

// Each example must stay loadable and must produce the chat URL the provider
// documents.
func TestProviderExamplesBuildTheDocumentedURL(t *testing.T) {
	want := map[string]string{
		"openai":      "https://api.openai.com/v1/chat/completions",
		"anthropic":   "https://api.anthropic.com/v1/messages",
		"gemini":      "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions",
		"mistral":     "https://api.mistral.ai/v1/chat/completions",
		"deepseek":    "https://api.deepseek.com/v1/chat/completions",
		"xai":         "https://api.x.ai/v1/chat/completions",
		"groq":        "https://api.groq.com/openai/v1/chat/completions",
		"openrouter":  "https://openrouter.ai/api/v1/chat/completions",
		"together":    "https://api.together.ai/v1/chat/completions",
		"fireworks":   "https://api.fireworks.ai/inference/v1/chat/completions",
		"cerebras":    "https://api.cerebras.ai/v1/chat/completions",
		"cohere":      "https://api.cohere.ai/compatibility/v1/chat/completions",
		"qwen":        "https://dashscope-intl.aliyuncs.com/compatible-mode/v1/chat/completions",
		"moonshot":    "https://api.moonshot.ai/v1/chat/completions",
		"zai":         "https://api.z.ai/api/paas/v4/chat/completions",
		"opencode-go": "https://opencode.ai/inference/go/v1/chat/completions",
		"ollama":      "http://localhost:11434/v1/chat/completions",
		"lm-studio":   "http://localhost:1234/v1/chat/completions",
		"vllm":        "http://localhost:8000/v1/chat/completions",
		"llama-cpp":   "http://localhost:8081/v1/chat/completions",
	}
	files, err := filepath.Glob("../../examples/providers/*.json")
	if err != nil || len(files) != len(want) {
		t.Fatalf("found %d example files (%v), want %d", len(files), err, len(want))
	}
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".json")
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		var provider struct {
			Name     string          `json:"name"`
			BaseURL  string          `json:"base_url"`
			Auth     string          `json:"auth_scheme"`
			Protocol string          `json:"api_protocol"`
			Compat   json.RawMessage `json:"compat"`
		}
		if err := json.Unmarshal(raw, &provider); err != nil {
			t.Fatalf("decode %s: %v", name, err)
		}
		compat, err := domain.ParseCompat(string(provider.Compat))
		if err != nil {
			t.Errorf("%s compat: %v", name, err)
		}
		if _, err := domain.ParseAuthScheme(provider.Auth); err != nil {
			t.Errorf("%s auth: %v", name, err)
		}
		protocol, err := domain.ParseAPIProtocol(provider.Protocol)
		if err != nil {
			t.Errorf("%s protocol: %v", name, err)
		}
		path := "/v1/chat/completions"
		if protocol == domain.ProtocolAnthropic {
			path = "/v1/messages"
		}
		if got := endpoint.Join(provider.BaseURL, compat.UpstreamPath(path)); got != want[name] || provider.Name != name {
			t.Errorf("%s builds %s, want %s", name, got, want[name])
		}
	}
}
