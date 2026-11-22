// Package resethint parses the reset hints upstreams send in rate-limit
// headers: delta seconds, Go durations, HTTP dates and RFC 3339 timestamps.
package resethint

import (
	"math"
	"net/http"
	"strconv"
	"time"
)

// unixThreshold separates a wait in seconds from an absolute unix timestamp.
const unixThreshold = 1_000_000_000

// Parse returns how long the hint asks to wait from now. Only a positive
// wait counts; anything else is not a usable hint.
func Parse(v string, now time.Time) (time.Duration, bool) {
	if v == "" {
		return 0, false
	}
	if secs, err := strconv.ParseInt(v, 10, 64); err == nil {
		if secs <= 0 {
			return 0, false
		}
		if secs >= unixThreshold {
			// Nine digits and up is an absolute timestamp, not a wait: some
			// providers send the reset epoch directly.
			return positive(time.Unix(secs, 0).Sub(now))
		}
		if secs > int64(math.MaxInt64)/int64(time.Second) {
			// A hint this large is still a long wait; clamp instead of
			// letting the seconds-to-nanoseconds multiplication wrap.
			return time.Duration(math.MaxInt64), true
		}
		return time.Duration(secs) * time.Second, true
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
