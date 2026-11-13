package domain_test

import (
	"testing"

	"gorizon-router/internal/domain"
)

func TestParseAuthScheme(t *testing.T) {
	for _, valid := range []string{"bearer", "x-api-key", "x-goog-api-key", "none"} {
		if _, err := domain.ParseAuthScheme(valid); err != nil {
			t.Errorf("ParseAuthScheme(%q) = %v", valid, err)
		}
	}
	if _, err := domain.ParseAuthScheme("basic"); err == nil {
		t.Error("ParseAuthScheme accepted an unknown scheme")
	}
}

func TestDefaultAuthScheme(t *testing.T) {
	cases := map[string]domain.AuthScheme{
		"anthropic": domain.AuthXAPIKey,
		"gemini":    domain.AuthXGoogAPIKey,
		"ollama":    domain.AuthNone,
		"openai":    domain.AuthBearer,
		"custom":    domain.AuthBearer,
	}
	for providerType, want := range cases {
		if got := domain.DefaultAuthScheme(providerType); got != want {
			t.Errorf("DefaultAuthScheme(%q) = %q, want %q", providerType, got, want)
		}
	}
}
