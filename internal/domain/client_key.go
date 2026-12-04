package domain

import (
	"net"
	"time"
)

// ClientKey is a virtual sk-grzn-... key. The raw text never reaches this
// struct: KeyHash is a SHA-256 digest for lookup, KeyPrefix is the display form.
type ClientKey struct {
	ID                int64
	Name              string
	KeyHash           string
	KeyPrefix         string
	AllowedModels     []string // empty means every model is allowed
	AllowedIPs        IPACL    // empty means every address is allowed
	RPMLimit          int64    // 0 means unlimited
	RPDLimit          int64    // 0 means unlimited
	TPMLimit          int64    // 0 means unlimited
	BudgetLimit       float64  // 0 means unlimited, in base currency
	BudgetUsed        float64
	BudgetWindowStart time.Time
	ResetPeriod       ResetPeriod
	CacheEnabled      bool
	Compression       CompressionConfig
	ExpiresAt         time.Time // zero means the key never expires
}

// Expired reports that the key stopped working before now.
func (k ClientKey) Expired(now time.Time) bool {
	return !k.ExpiresAt.IsZero() && !now.Before(k.ExpiresAt)
}

// AllowsModel reports whether the key may call the model or combo publicID.
func (k ClientKey) AllowsModel(publicID string) bool {
	if len(k.AllowedModels) == 0 {
		return true
	}
	for _, allowed := range k.AllowedModels {
		if allowed == publicID {
			return true
		}
	}
	return false
}

func (k ClientKey) AllowsIP(ip net.IP) bool {
	return k.AllowedIPs.Allows(ip)
}

// BudgetExhausted reports whether spending reached BudgetLimit. BudgetLimit 0 means no budget.
func (k ClientKey) BudgetExhausted() bool {
	return k.BudgetLimit > 0 && k.BudgetUsed >= k.BudgetLimit
}
