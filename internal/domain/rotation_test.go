package domain_test

import (
	"testing"

	"gorizon-router/internal/domain"
)

func TestParseRotationStrategy(t *testing.T) {
	for _, s := range []string{"round_robin", "least_used", "failover"} {
		if _, err := domain.ParseRotationStrategy(s); err != nil {
			t.Errorf("ParseRotationStrategy(%q): %v", s, err)
		}
	}
	for _, s := range []string{"", "random", "weighted"} {
		if _, err := domain.ParseRotationStrategy(s); err == nil {
			t.Errorf("ParseRotationStrategy(%q) succeeded, want error", s)
		}
	}
}
