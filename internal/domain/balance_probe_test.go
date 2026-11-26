package domain_test

import (
	"encoding/json"
	"strings"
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

// low_balance belongs to a rule that was never implemented. A stored row may
// still carry it: the probe must parse and the key must disappear on save.
func TestBalanceProbeDropsTheRemovedLowBalance(t *testing.T) {
	probe, err := domain.ParseBalanceProbe(`{"path":"/balance","fields":{"balance":"value"},"low_balance":5}`)
	if err != nil {
		t.Fatalf("ParseBalanceProbe: %v", err)
	}
	if probe.Path != "/balance" {
		t.Errorf("path = %q", probe.Path)
	}
	encoded, err := json.Marshal(probe)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if strings.Contains(string(encoded), "low_balance") {
		t.Errorf("encoded probe = %s, want the retired key dropped", encoded)
	}
}
