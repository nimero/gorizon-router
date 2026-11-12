package domain_test

import (
	"testing"

	"gorizon-router/internal/domain"
)

func TestParseComboStrategy(t *testing.T) {
	for _, s := range []string{"fallback", "weighted_round_robin", "least_latency", "cheapest_first", "conditional"} {
		if _, err := domain.ParseComboStrategy(s); err != nil {
			t.Errorf("ParseComboStrategy(%q): %v", s, err)
		}
	}
	for _, s := range []string{"", "Fallback", "magic"} {
		if _, err := domain.ParseComboStrategy(s); err == nil {
			t.Errorf("ParseComboStrategy(%q) succeeded, want error", s)
		}
	}
}
