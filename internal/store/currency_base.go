package store

import (
	"context"
	"strings"

	"gorizon-router/internal/domain"
)

func loadCurrencyBase(ctx context.Context, conn queryer) string {
	var raw string
	if err := conn.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'currency'`).Scan(&raw); err != nil {
		return "USD"
	}
	if strings.TrimSpace(raw) == "" {
		return "USD"
	}
	converter, err := ParseCurrency(raw)
	if err != nil {
		return "USD"
	}
	return converter.Base()
}

func applyEffectiveCurrency(models []domain.Model, providers []domain.Provider, base string) {
	if base == "" {
		base = "USD"
	}
	byID := make(map[int64]string, len(providers))
	for _, provider := range providers {
		byID[provider.ID] = provider.PriceCurrency
	}
	for i := range models {
		if models[i].Currency != "" {
			continue
		}
		if currency := byID[models[i].ProviderID]; currency != "" {
			models[i].Currency = currency
			continue
		}
		models[i].Currency = base
	}
}
