package endpoint_test

import (
	"testing"

	"gorizon-router/internal/endpoint"
)

func TestJoinDoesNotRepeatTheBasePath(t *testing.T) {
	tests := []struct {
		base string
		path string
		want string
	}{
		{"https://api.example.com", "/v1/chat/completions", "https://api.example.com/v1/chat/completions"},
		{"https://api.example.com/v1", "/v1/chat/completions", "https://api.example.com/v1/chat/completions"},
		{"https://api.example.com/v1/", "/v1/chat/completions", "https://api.example.com/v1/chat/completions"},
		{"https://openrouter.ai/api/v1", "/api/v1/auth/key", "https://openrouter.ai/api/v1/auth/key"},
		{"https://openrouter.ai/api", "/api/v1/auth/key", "https://openrouter.ai/api/v1/auth/key"},
		{"https://api.example.com/v1beta", "/v1beta/models", "https://api.example.com/v1beta/models"},
		{"https://api.example.com/v1", "chat/completions", "https://api.example.com/v1/chat/completions"},
		{"https://api.example.com", "/v2/chat", "https://api.example.com/v2/chat"},
	}
	for _, test := range tests {
		if got := endpoint.Join(test.base, test.path); got != test.want {
			t.Errorf("Join(%q, %q) = %q, want %q", test.base, test.path, got, test.want)
		}
	}
}
