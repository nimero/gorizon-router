package domain

import "time"

// ProviderKey is one upstream credential inside a provider's key pool.
type ProviderKey struct {
	ID            int64
	ProviderID    int64
	Name          string
	APIKey        Secret
	Weight        int
	Status        KeyStatus
	CooldownUntil time.Time // zero when the key is not cooling down
	StickyProxyID *int64    // nil means no sticky proxy binding
	Quota         QuotaRule // zero means no local rolling-window rule
	LastUsedAt    time.Time // zero until the key serves its first request
	LastResult    string    // status code, "timeout" or "connect"; runtime state only
	LastResultAt  time.Time
}

// Available reports whether the key may serve at now. A cooldown ends at
// CooldownUntil; exhausted and disabled keys need an admin.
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

// Limit rests an active or cooling key until the given instant. It never
// shortens an existing cooldown, and dead keys stay dead.
func (k *ProviderKey) Limit(until time.Time) {
	if k.Status != KeyActive && k.Status != KeyCooldown {
		return
	}
	if k.Status == KeyCooldown && !until.After(k.CooldownUntil) {
		return
	}
	k.Status = KeyCooldown
	k.CooldownUntil = until
}

// Kill marks the key exhausted after the upstream rejected it. Disabled
// keys stay disabled.
func (k *ProviderKey) Kill() {
	if k.Status != KeyDisabled {
		k.Status = KeyExhausted
	}
}

// Thaw returns a cooldown whose window has passed to active.
func (k *ProviderKey) Thaw(now time.Time) {
	if k.Status == KeyCooldown && !now.Before(k.CooldownUntil) {
		k.Status = KeyActive
	}
}
