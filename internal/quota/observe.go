// Package quota tracks provider quota: passive response-header sniffing, a
// local rolling-window estimator and polled account balances.
package quota

import (
	"net/http"
	"strconv"
	"time"

	"gorizon-router/internal/resethint"
)

// Observation is one quota reading. Nil fields were not reported upstream.
type Observation struct {
	RemainingRequests *int64
	RemainingTokens   *int64
	LimitRequests     *int64
	LimitTokens       *int64
	ResetsAt          time.Time
	Balance           *float64
	Currency          string
	At                time.Time
}

// Anthropic names come first: when a response carries both families, the
// provider-specific values win.
var (
	remainingRequestNames = []string{"anthropic-ratelimit-requests-remaining", "x-ratelimit-remaining-requests"}
	remainingTokenNames   = []string{"anthropic-ratelimit-tokens-remaining", "x-ratelimit-remaining-tokens"}
	limitRequestNames     = []string{"anthropic-ratelimit-requests-limit", "x-ratelimit-limit-requests"}
	limitTokenNames       = []string{"anthropic-ratelimit-tokens-limit", "x-ratelimit-limit-tokens"}
	resetNames            = []string{
		"anthropic-ratelimit-requests-reset",
		"anthropic-ratelimit-tokens-reset",
		"x-ratelimit-reset-requests",
		"x-ratelimit-reset-tokens",
	}
)

// ParseHeaders reads the quota observation from provider response headers.
func ParseHeaders(h http.Header, now time.Time) Observation {
	return Observation{
		RemainingRequests: firstInt(h, remainingRequestNames...),
		RemainingTokens:   firstInt(h, remainingTokenNames...),
		LimitRequests:     firstInt(h, limitRequestNames...),
		LimitTokens:       firstInt(h, limitTokenNames...),
		ResetsAt:          earliestReset(h, now),
		At:                now,
	}
}

func firstInt(h http.Header, names ...string) *int64 {
	for _, name := range names {
		raw := h.Get(name)
		if raw == "" {
			continue
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			continue
		}
		return &n
	}
	return nil
}

func earliestReset(h http.Header, now time.Time) time.Time {
	var earliest time.Time
	for _, name := range resetNames {
		d, ok := resethint.Parse(h.Get(name), now)
		if !ok {
			continue
		}
		at := now.Add(d)
		if earliest.IsZero() || at.Before(earliest) {
			earliest = at
		}
	}
	return earliest
}
