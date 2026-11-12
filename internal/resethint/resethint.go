// Package resethint parses the reset hints upstreams send in rate-limit
// headers: delta seconds, Go durations, HTTP dates and RFC 3339 timestamps.
package resethint

import (
	"net/http"
	"strconv"
	"time"
)

// Parse returns how long the hint asks to wait from now. Only a positive
// wait counts; anything else is not a usable hint.
func Parse(v string, now time.Time) (time.Duration, bool) {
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
	if d <= 0 {
		return 0, false
	}
	return d, true
}
