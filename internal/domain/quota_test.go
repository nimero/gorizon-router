package domain_test

import (
	"testing"
	"time"

	"gorizon-router/internal/domain"
)

func TestQuotaRuleValid(t *testing.T) {
	tests := []struct {
		name string
		rule domain.QuotaRule
		want bool
	}{
		{"zero rule means none", domain.QuotaRule{}, false},
		{"window without a limit", domain.QuotaRule{Window: time.Hour}, false},
		{"limit without a window", domain.QuotaRule{Requests: 45}, false},
		{"request rule", domain.QuotaRule{Requests: 45, Window: 5 * time.Hour}, true},
		{"token rule", domain.QuotaRule{Tokens: 1_500_000, Window: 24 * time.Hour}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.rule.Valid(); got != tt.want {
				t.Errorf("Valid = %v, want %v", got, tt.want)
			}
		})
	}
}
