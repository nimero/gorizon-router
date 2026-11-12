package domain

// ClientKey is a virtual sk-grzn-... key issued to a Gorizon client. The raw
// key text never reaches this struct: KeyHash is a SHA-256 hex digest used
// for lookup, KeyPrefix is a short display form for logs and UI.
type ClientKey struct {
	ID            int64
	Name          string
	KeyHash       string
	KeyPrefix     string
	AllowedModels []string // empty means every model is allowed
	RPMLimit      int64    // 0 means unlimited
	TPMLimit      int64    // 0 means unlimited
	BudgetLimit   float64  // 0 means unlimited, in base currency
	BudgetUsed    float64
	ResetPeriod   ResetPeriod
	CacheEnabled  bool
}

// AllowsModel reports whether the key may call a model or combo by its
// public ID.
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

// BudgetExhausted reports whether the key has spent its budget. A key with
// BudgetLimit 0 has no budget and is never exhausted.
func (k ClientKey) BudgetExhausted() bool {
	return k.BudgetLimit > 0 && k.BudgetUsed >= k.BudgetLimit
}
