package domain_test

import (
	"testing"

	"gorizon-router/internal/domain"
)

func TestBalanceProbeValidation(t *testing.T) {
	base := "https://api.example.com"
	valid := domain.BalanceProbe{
		Path: "/v1/balance", Method: "get",
		Fields:   domain.BalanceProbeFields{Total: "data.limit", Used: "data.usage"},
		Currency: "usd", Interval: "10m",
	}
	if err := valid.Validate(base); err != nil {
		t.Fatalf("valid probe: %v", err)
	}
	if valid.Method != "GET" || valid.Currency != "USD" || valid.Divisor != 1 {
		t.Errorf("normalized probe = %+v", valid)
	}

	for _, probe := range []domain.BalanceProbe{
		{Path: "relative", Fields: domain.BalanceProbeFields{Balance: "value"}},
		{Path: "/v1/balance", Fields: domain.BalanceProbeFields{Balance: "value"}, Interval: "30s"},
		{Path: "/v1/balance", Fields: domain.BalanceProbeFields{Balance: "value"}, Interval: "25h"},
		{Path: "/v1/balance", Fields: domain.BalanceProbeFields{}},
		{Path: "https://other.example/v1/balance", Fields: domain.BalanceProbeFields{Balance: "value"}},
		{Path: "/v1/balance", Fields: domain.BalanceProbeFields{Balance: "a.b.c.d.e.f.g.h.i"}},
		{Path: "/v1/balance", Fields: domain.BalanceProbeFields{Balance: "value"}, Currency: "US"},
	} {
		if err := probe.Validate(base); err == nil {
			t.Errorf("invalid probe %+v accepted", probe)
		}
	}

	sameOrigin := domain.BalanceProbe{
		Path: "https://api.example.com/v1/balance", Fields: domain.BalanceProbeFields{Balance: "value"},
	}
	if err := sameOrigin.Validate(base); err != nil {
		t.Errorf("same-origin URL: %v", err)
	}
}

func TestBalanceProbePresetsValidate(t *testing.T) {
	baseURLs := map[string]string{
		"openrouter": "https://openrouter.ai/api",
		"deepseek":   "https://api.deepseek.com",
	}
	for _, preset := range domain.BalanceProbePresets() {
		probe := preset.Config
		if err := probe.Validate(baseURLs[preset.ID]); err != nil {
			t.Errorf("%s: %v", preset.ID, err)
		}
	}
}

func TestLookupBalancePath(t *testing.T) {
	root := map[string]any{
		"data": map[string]any{"items": []any{map[string]any{"balance": "42.5"}}},
	}
	value, ok := domain.LookupBalancePath(root, "data.items[0].balance")
	if !ok || value != "42.5" {
		t.Errorf("lookup = %v, %v", value, ok)
	}
	if _, ok := domain.LookupBalancePath(root, "data.items[1].balance"); ok {
		t.Error("out-of-range path resolved")
	}
	if _, ok := domain.LookupBalancePath(root, "data.missing"); ok {
		t.Error("missing path resolved")
	}
}
