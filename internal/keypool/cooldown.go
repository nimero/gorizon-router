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

// cooldownFor returns how long a rate-limited key rests. The longest usable
// hint wins; without one the default applies. No key rests longer than
// maxCooldown, so one long subscription window cannot park it forever.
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
