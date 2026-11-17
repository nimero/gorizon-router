package domain

import (
	"net"
	"time"
)

// ClientKey is a virtual sk-grzn-... key issued to a Gorizon client. The raw
// key text never reaches this struct: KeyHash is a SHA-256 hex digest used
// for lookup, KeyPrefix is a short display form for logs and UI.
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

// AllowsIP reports whether the request address passes the key allow-list.
func (k ClientKey) AllowsIP(ip net.IP) bool {
	return k.AllowedIPs.Allows(ip)
}

// BudgetExhausted reports whether spending reached BudgetLimit. BudgetLimit 0 means no budget.
func (k ClientKey) BudgetExhausted() bool {
	return k.BudgetLimit > 0 && k.BudgetUsed >= k.BudgetLimit
}
