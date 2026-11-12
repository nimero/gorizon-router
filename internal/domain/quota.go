package domain

import "time"

// QuotaRule is a local rolling-window limit for one provider key, used when
// the upstream does not report exact remaining quota. The zero value means
// no rule.
type QuotaRule struct {
	Requests int64
	Tokens   int64
	Window   time.Duration
}

// Valid reports whether the rule has a window and at least one limit.
func (r QuotaRule) Valid() bool {
	return r.Window > 0 && (r.Requests > 0 || r.Tokens > 0)
}
