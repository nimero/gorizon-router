package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"gorizon-router/internal/currency"
)

// SaveCurrency upserts settings["currency"] so the next load uses the rates.
func SaveCurrency(ctx context.Context, conn *sql.DB, converter *currency.Converter) error {
	return SaveCurrencySync(ctx, conn, converter, time.Time{})
}

// SaveCurrencySync stores the converter and, when at is set, the successful
// sync timestamp in one transaction.
func SaveCurrencySync(ctx context.Context, conn *sql.DB, converter *currency.Converter, at time.Time) error {
	payload, err := json.Marshal(map[string]any{
		"base":  converter.Base(),
		"rates": converter.Rates(),
	})
	if err != nil {
		return fmt.Errorf("store: encode currency: %w", err)
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin currency save: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO settings (key, value) VALUES ('currency', ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value
	`, string(payload)); err != nil {
		return fmt.Errorf("store: save currency: %w", err)
	}
	if !at.IsZero() {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO settings (key, value) VALUES ('currency_sync_at', ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value
		`, strconv.FormatInt(at.Unix(), 10)); err != nil {
			return fmt.Errorf("store: save currency sync time: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit currency save: %w", err)
	}
	return nil
}
