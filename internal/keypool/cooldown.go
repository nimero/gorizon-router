package keypool

import (
	"net/http"
	"strconv"
	"time"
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
		if d, ok := parseReset(h.Get(name), now); ok && d > longest {
			longest = d
		}
	}
	if longest == 0 {
		longest = defaultCooldown
	}
	return min(longest, maxCooldown)
}

// parseReset reads one reset hint: delta seconds, a Go duration such as
// "20s", an HTTP date, or an RFC 3339 timestamp. Only a positive wait counts.
func parseReset(v string, now time.Time) (time.Duration, bool) {
	if v == "" {
		return 0, false
	}
	if secs, err := strconv.Atoi(v); err == nil {
		return positive(time.Duration(secs) * time.Second)
	}
	if d, err := time.ParseDuration(v); err == nil {
		return positive(d)
	}
	if t, err := http.ParseTime(v); err == nil {
		return positive(t.Sub(now))
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return positive(t.Sub(now))
	}
	return 0, false
}

func positive(d time.Duration) (time.Duration, bool) {
	return d, d > 0
}
