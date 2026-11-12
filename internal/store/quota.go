package store

import (
	"encoding/json"
	"fmt"
	"time"

	"gorizon-router/internal/domain"
)

// parseQuotaRule decodes quota_config_json, for example
// {"requests":45,"tokens":0,"window":"5h"}.
func parseQuotaRule(raw string) (domain.QuotaRule, error) {
	var cfg struct {
		Requests int64  `json:"requests"`
		Tokens   int64  `json:"tokens"`
		Window   string `json:"window"`
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return domain.QuotaRule{}, fmt.Errorf("parse quota_config_json: %w", err)
	}
	window, err := time.ParseDuration(cfg.Window)
	if err != nil {
		return domain.QuotaRule{}, fmt.Errorf("parse quota window: %w", err)
	}
	rule := domain.QuotaRule{Requests: cfg.Requests, Tokens: cfg.Tokens, Window: window}
	if !rule.Valid() {
		return domain.QuotaRule{}, fmt.Errorf("invalid quota rule: requests=%d tokens=%d window=%q", cfg.Requests, cfg.Tokens, cfg.Window)
	}
	return rule, nil
}
