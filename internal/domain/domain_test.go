package domain_test

import (
	"testing"
	"time"

	"gorizon-router/internal/domain"
)

func TestParseModality(t *testing.T) {
	for _, s := range []string{"chat", "embedding", "tts", "stt", "image", "video", "rerank"} {
		if m, err := domain.ParseModality(s); err != nil {
			t.Errorf("ParseModality(%q): %v", s, err)
		} else if m.Valid() != true {
			t.Errorf("ParseModality(%q) returned invalid modality", s)
		}
	}
	for _, s := range []string{"", "Chat", "brainwave", "speech"} {
		if _, err := domain.ParseModality(s); err == nil {
			t.Errorf("ParseModality(%q) succeeded, want error", s)
		}
	}
}

func TestParseKeyStatus(t *testing.T) {
	for _, s := range []string{"active", "cooldown", "exhausted", "disabled"} {
		if _, err := domain.ParseKeyStatus(s); err != nil {
			t.Errorf("ParseKeyStatus(%q): %v", s, err)
		}
	}
	for _, s := range []string{"", "Active", "frozen"} {
		if _, err := domain.ParseKeyStatus(s); err == nil {
			t.Errorf("ParseKeyStatus(%q) succeeded, want error", s)
		}
	}
}

func TestParseResetPeriod(t *testing.T) {
	for _, s := range []string{"never", "daily", "monthly"} {
		if _, err := domain.ParseResetPeriod(s); err != nil {
			t.Errorf("ParseResetPeriod(%q): %v", s, err)
		}
	}
	for _, s := range []string{"", "weekly", "hourly"} {
		if _, err := domain.ParseResetPeriod(s); err == nil {
			t.Errorf("ParseResetPeriod(%q) succeeded, want error", s)
		}
	}
}

func TestModelPublicIDPrefersAlias(t *testing.T) {
	withAlias := domain.Model{ModelID: "deepseek-chat", Alias: "cheap-chat"}
	if got := withAlias.PublicID(); got != "cheap-chat" {
		t.Errorf("PublicID = %q, want cheap-chat", got)
	}

	withoutAlias := domain.Model{ModelID: "deepseek-chat"}
	if got := withoutAlias.PublicID(); got != "deepseek-chat" {
		t.Errorf("PublicID = %q, want deepseek-chat", got)
	}
}

func TestClientKeyAllowsModel(t *testing.T) {
	open := domain.ClientKey{}
	if !open.AllowsModel("gpt-4o") {
		t.Error("key without ACL denied gpt-4o, want allowed")
	}

	gated := domain.ClientKey{AllowedModels: []string{"smart-combo", "deepseek-chat"}}
	if !gated.AllowsModel("smart-combo") {
		t.Error("ACL member denied, want allowed")
	}
	if gated.AllowsModel("gpt-4o") {
		t.Error("non-member allowed, want denied")
	}
}

func TestClientKeyBudgetExhausted(t *testing.T) {
	unlimited := domain.ClientKey{BudgetUsed: 1e9}
	if unlimited.BudgetExhausted() {
		t.Error("key without budget limit reported exhausted")
	}

	under := domain.ClientKey{BudgetLimit: 10, BudgetUsed: 9.99}
	if under.BudgetExhausted() {
		t.Error("key under budget reported exhausted")
	}

	over := domain.ClientKey{BudgetLimit: 10, BudgetUsed: 10}
	if !over.BudgetExhausted() {
		t.Error("key at budget limit not reported exhausted")
	}
}

// Provider key availability is the cooldown contract the router will rely
// on in phase 3: active always serves, cooldown serves once its window has
// passed, exhausted and disabled never serve.
func TestProviderKeyAvailable(t *testing.T) {
	until := time.Unix(1000, 0).UTC()

	tests := []struct {
		name string
		key  domain.ProviderKey
		now  time.Time
		want bool
	}{
		{"active serves", domain.ProviderKey{Status: domain.KeyActive}, nowPlus(9999), true},
		{"cooldown before window end is frozen", domain.ProviderKey{Status: domain.KeyCooldown, CooldownUntil: until}, until.Add(-time.Second), false},
		{"cooldown at window end serves", domain.ProviderKey{Status: domain.KeyCooldown, CooldownUntil: until}, until, true},
		{"cooldown after window end serves", domain.ProviderKey{Status: domain.KeyCooldown, CooldownUntil: until}, until.Add(time.Second), true},
		{"exhausted never serves", domain.ProviderKey{Status: domain.KeyExhausted}, nowPlus(9999), false},
		{"disabled never serves", domain.ProviderKey{Status: domain.KeyDisabled}, nowPlus(9999), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.key.Available(tt.now); got != tt.want {
				t.Errorf("Available = %v, want %v", got, tt.want)
			}
		})
	}
}

func nowPlus(seconds int64) time.Time {
	return time.Unix(seconds, 0).UTC()
}

// A cooldown with the zero time means "not frozen": the window already ended.
func TestProviderKeyAvailableWithZeroCooldown(t *testing.T) {
	key := domain.ProviderKey{Status: domain.KeyCooldown}
	if !key.Available(time.Unix(1, 0).UTC()) {
		t.Error("cooldown with zero cooldown_until reported frozen, want available")
	}
}
