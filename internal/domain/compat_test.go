package domain_test

import (
	"strings"
	"testing"

	"gorizon-router/internal/domain"
)

func TestParseCompatNormalizesAndAuthenticates(t *testing.T) {
	raw := `{
		"strip_fields":[" store ","store"],
		"rename_fields":{"max_completion_tokens":"max_tokens"},
		"role_mapping":{"developer":"system"},
		"merge_consecutive_roles":true,
		"strip_empty_tool_content":true,
		"auth_header":"x-api-key",
		"auth_prefix":"",
		"extra_headers":{"User-Agent":"gorizon-router/0.1.0"},
		"endpoint_overrides":{"/v1/chat/completions":"/chat/completions"}
	}`
	cfg, err := domain.ParseCompat(raw)
	if err != nil {
		t.Fatalf("ParseCompat: %v", err)
	}
	if len(cfg.StripFields) != 1 || cfg.StripFields[0] != "store" {
		t.Errorf("strip fields = %v", cfg.StripFields)
	}
	if cfg.RenameFields["max_completion_tokens"] != "max_tokens" {
		t.Errorf("rename fields = %v", cfg.RenameFields)
	}
	if !cfg.MergeConsecutiveRoles || !cfg.StripEmptyToolContent {
		t.Errorf("flags were lost: %+v", cfg)
	}
	header, value, ok := cfg.Auth("secret")
	if !ok || header != "x-api-key" || value != "secret" {
		t.Errorf("auth = %q %q %v, want a raw x-api-key", header, value, ok)
	}
	if got := cfg.UpstreamPath("/v1/chat/completions"); got != "/chat/completions" {
		t.Errorf("override = %q", got)
	}
	if got := cfg.UpstreamPath("/v1/models"); got != "/v1/models" {
		t.Errorf("unmatched path = %q", got)
	}
}

func TestCompatAuthDefaults(t *testing.T) {
	cfg, err := domain.ParseCompat(`{"auth_header":"Authorization"}`)
	if err != nil {
		t.Fatalf("ParseCompat: %v", err)
	}
	header, value, ok := cfg.Auth("secret")
	if !ok || header != "Authorization" || value != "Bearer secret" {
		t.Errorf("auth = %q %q %v", header, value, ok)
	}

	cfg, err = domain.ParseCompat(`{"auth_prefix":"Token "}`)
	if err != nil {
		t.Fatalf("ParseCompat: %v", err)
	}
	header, value, ok = cfg.Auth("secret")
	if !ok || header != "Authorization" || value != "Token secret" {
		t.Errorf("auth = %q %q %v", header, value, ok)
	}
}

func TestParseCompatRejectsUnknownAndUnsafeValues(t *testing.T) {
	cases := []string{
		`{"unknown":true}`,
		`{"extra_headers":{"Host":"example.com"}}`,
		`{"extra_headers":{"X-Test":"bad\nvalue"}}`,
		`{"auth_header":"Host"}`,
		`{"endpoint_overrides":{"v1/chat":"/chat"}}`,
		`{"rename_fields":{"a":"b","b":"c"}}`,
		`{"strip_fields":["store"],"rename_fields":{"store":"max_tokens"}}`,
	}
	for _, raw := range cases {
		if _, err := domain.ParseCompat(raw); err == nil {
			t.Errorf("ParseCompat accepted %s", raw)
		}
	}
}

func TestCompatPresetsAreValid(t *testing.T) {
	presets := domain.CompatPresets()
	if len(presets) == 0 {
		t.Fatal("no presets")
	}
	foundMistral := false
	for _, preset := range presets {
		if preset.ID == "" || preset.Name == "" {
			t.Errorf("preset without id or name: %+v", preset)
		}
		if err := preset.Config.Validate(); err != nil {
			t.Errorf("preset %q: %v", preset.ID, err)
		}
		if strings.EqualFold(preset.ID, "mistral") {
			foundMistral = true
			if !preset.Config.MergeConsecutiveRoles {
				t.Error("Mistral preset must merge consecutive roles")
			}
		}
	}
	if !foundMistral {
		t.Error("Mistral preset is missing")
	}
}
