package quota_test

import (
	"net/http"
	"testing"
	"time"

	"gorizon-router/internal/quota"
)

func TestParseHeadersReadsStandardRateLimits(t *testing.T) {
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	h := http.Header{
		"X-Ratelimit-Remaining-Requests": {"99"},
		"X-Ratelimit-Remaining-Tokens":   {"5000"},
		"X-Ratelimit-Limit-Requests":     {"100"},
		"X-Ratelimit-Limit-Tokens":       {"6000"},
		"X-Ratelimit-Reset-Requests":     {"1s"},
		"X-Ratelimit-Reset-Tokens":       {"6m0s"},
	}

	obs := quota.ParseHeaders(h, now)

	if obs.RemainingRequests == nil || *obs.RemainingRequests != 99 {
		t.Errorf("remaining requests = %v, want 99", obs.RemainingRequests)
	}
	if obs.RemainingTokens == nil || *obs.RemainingTokens != 5000 {
		t.Errorf("remaining tokens = %v, want 5000", obs.RemainingTokens)
	}
	if obs.LimitRequests == nil || *obs.LimitRequests != 100 {
		t.Errorf("limit requests = %v, want 100", obs.LimitRequests)
	}
	if obs.LimitTokens == nil || *obs.LimitTokens != 6000 {
		t.Errorf("limit tokens = %v, want 6000", obs.LimitTokens)
	}
	if want := now.Add(time.Second); !obs.ResetsAt.Equal(want) {
		t.Errorf("resets at = %v, want the earliest hint %v", obs.ResetsAt, want)
	}
	if !obs.At.Equal(now) {
		t.Errorf("observed at = %v, want %v", obs.At, now)
	}
}

func TestParseHeadersPrefersAnthropicValues(t *testing.T) {
	h := http.Header{
		"X-Ratelimit-Remaining-Requests":         {"10"},
		"Anthropic-Ratelimit-Requests-Remaining": {"7"},
		"X-Ratelimit-Reset-Tokens":               {"10m"},
		"Anthropic-Ratelimit-Tokens-Reset":       {"2m"},
	}

	obs := quota.ParseHeaders(h, time.Now())

	if obs.RemainingRequests == nil || *obs.RemainingRequests != 7 {
		t.Errorf("remaining requests = %v, want the anthropic value 7", obs.RemainingRequests)
	}
	if d := time.Until(obs.ResetsAt); d > 2*time.Minute+time.Second || d < 2*time.Minute-time.Second {
		t.Errorf("resets in %v, want the earliest hint near 2m", d)
	}
}

func TestParseHeadersIgnoresMissingAndInvalidValues(t *testing.T) {
	h := http.Header{
		"X-Ratelimit-Remaining-Requests": {"many"},
		"X-Ratelimit-Remaining-Tokens":   {"-5"},
		"X-Ratelimit-Reset-Requests":     {"soon"},
	}

	obs := quota.ParseHeaders(h, time.Now())

	if obs.RemainingRequests != nil || obs.RemainingTokens != nil {
		t.Errorf("invalid values parsed: requests=%v tokens=%v", obs.RemainingRequests, obs.RemainingTokens)
	}
	if !obs.ResetsAt.IsZero() {
		t.Errorf("resets at = %v, want zero for an unusable hint", obs.ResetsAt)
	}
}
