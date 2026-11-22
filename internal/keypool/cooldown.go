package keypool

import (
	"net/http"
	"time"

	"gorizon-router/internal/resethint"
)

const (
	defaultCooldown = time.Minute
	maxCooldown     = 30 * time.Minute
)

// resetHeaders are the upstream hints that say when a rate limit clears.
var resetHeaders = []string{
	"Retry-After",
	"x-ratelimit-reset",
	"x-ratelimit-reset-requests",
	"x-ratelimit-reset-tokens",
	"anthropic-ratelimit-requests-reset",
	"anthropic-ratelimit-tokens-reset",
}

// cooldownFor returns the longest usable hint, at least one second and at most
// maxCooldown, or the default.
func cooldownFor(h http.Header, now time.Time) time.Duration {
	var longest time.Duration
	for _, name := range resetHeaders {
		if d, ok := resethint.Parse(h.Get(name), now); ok && d > longest {
			longest = d
		}
	}
	if longest == 0 {
		longest = defaultCooldown
	}
	if longest < time.Second {
		longest = time.Second
	}
	return min(longest, maxCooldown)
}
