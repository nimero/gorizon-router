package domain

import "time"

// ProviderKey is one upstream credential inside a provider's key pool.
type ProviderKey struct {
	ID            int64
	ProviderID    int64
	Name          string
	Weight        int
	Status        KeyStatus
	CooldownUntil time.Time // zero when the key is not cooling down
	StickyProxyID *int64    // nil means no sticky proxy binding
}

// Available reports whether the key may serve a request at now. A cooldown
// ends as soon as CooldownUntil passes; exhausted and disabled keys stay
// unavailable until an admin intervenes.
func (k ProviderKey) Available(now time.Time) bool {
	switch k.Status {
	case KeyActive:
		return true
	case KeyCooldown:
		return !now.Before(k.CooldownUntil)
	default:
		return false
	}
}
