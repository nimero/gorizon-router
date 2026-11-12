package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"gorizon-router/internal/currency"
)

// SaveCurrency upserts settings["currency"] so the next load uses the rates.
func SaveCurrency(ctx context.Context, conn *sql.DB, converter *currency.Converter) error {
	payload, err := json.Marshal(map[string]any{
		"base":  converter.Base(),
		"rates": converter.Rates(),
	})
	if err != nil {
		return fmt.Errorf("store: encode currency: %w", err)
	}
	_, err = conn.ExecContext(ctx, `
		INSERT INTO settings (key, value) VALUES ('currency', ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value
	`, string(payload))
	if err != nil {
		return fmt.Errorf("store: save currency: %w", err)
	}
	return nil
}
