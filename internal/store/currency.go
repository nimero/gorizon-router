package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"gorizon-router/internal/currency"
)

// LoadCurrency reads the settings row keyed "currency":
// {"base":"USD","rates":{"EUR":1.1}}.
func LoadCurrency(ctx context.Context, conn *sql.DB) (*currency.Converter, error) {
	var raw string
	err := conn.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'currency'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return currency.New("USD", nil)
	}
	if err != nil {
		return nil, fmt.Errorf("store: read currency settings: %w", err)
	}
	return ParseCurrency(raw)
}

// ParseCurrency decodes and validates a currency settings value.
func ParseCurrency(raw string) (*currency.Converter, error) {
	var cfg struct {
		Base  string             `json:"base"`
		Rates map[string]float64 `json:"rates"`
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, fmt.Errorf("store: parse currency settings: %w", err)
	}
	return currency.New(cfg.Base, cfg.Rates)
}
