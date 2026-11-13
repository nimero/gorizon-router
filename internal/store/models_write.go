package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"gorizon-router/internal/domain"
)

// ModelInput is one model row from the provider accordion.
type ModelInput struct {
	ModelID       string
	Alias         string
	Modality      domain.Modality
	InputPrice    float64
	OutputPrice   float64
	Currency      string
	ContextLength int
	Enabled       bool
}

func validateModelInput(in ModelInput) error {
	if strings.TrimSpace(in.ModelID) == "" {
		return fmt.Errorf("model id is required")
	}
	if !in.Modality.Valid() {
		return fmt.Errorf("unknown modality %q", in.Modality)
	}
	if in.InputPrice < 0 || in.OutputPrice < 0 {
		return fmt.Errorf("model prices must not be negative")
	}
	if in.ContextLength < 0 {
		return fmt.Errorf("context length must not be negative")
	}
	if in.Currency == "" {
		in.Currency = "USD"
	}
	if len(in.Currency) != 3 {
		return fmt.Errorf("currency must be a three-letter code")
	}
	return nil
}

// CreateModel inserts one model and returns its id.
func CreateModel(ctx context.Context, conn *sql.DB, providerID int64, in ModelInput) (int64, error) {
	if err := validateModelInput(in); err != nil {
		return 0, fmt.Errorf("store: create model: %w", err)
	}
	if in.Currency == "" {
		in.Currency = "USD"
	}
	result, err := conn.ExecContext(ctx, `
		INSERT INTO models (provider_id, model_id, alias, modality, input_price, output_price, currency, context_length, is_enabled)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, providerID, in.ModelID, nullString(in.Alias), string(in.Modality), in.InputPrice, in.OutputPrice,
		strings.ToUpper(in.Currency), in.ContextLength, boolInt(in.Enabled))
	if err != nil {
		return 0, fmt.Errorf("store: insert model: %w", err)
	}
	return result.LastInsertId()
}

// UpdateModel replaces every editable field of one model row.
func UpdateModel(ctx context.Context, conn *sql.DB, providerID, modelRowID int64, in ModelInput) (bool, error) {
	if err := validateModelInput(in); err != nil {
		return false, fmt.Errorf("store: update model: %w", err)
	}
	if in.Currency == "" {
		in.Currency = "USD"
	}
	result, err := conn.ExecContext(ctx, `
		UPDATE models SET
			model_id = ?, alias = ?, modality = ?, input_price = ?, output_price = ?,
			currency = ?, context_length = ?, is_enabled = ?
		WHERE id = ? AND provider_id = ?
	`, in.ModelID, nullString(in.Alias), string(in.Modality), in.InputPrice, in.OutputPrice,
		strings.ToUpper(in.Currency), in.ContextLength, boolInt(in.Enabled), modelRowID, providerID)
	if err != nil {
		return false, fmt.Errorf("store: update model: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: update model rows: %w", err)
	}
	return affected > 0, nil
}

// DeleteModel removes one model row of a provider.
func DeleteModel(ctx context.Context, conn *sql.DB, providerID, modelRowID int64) (bool, error) {
	result, err := conn.ExecContext(ctx, `DELETE FROM models WHERE id = ? AND provider_id = ?`, modelRowID, providerID)
	if err != nil {
		return false, fmt.Errorf("store: delete model: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: delete model rows: %w", err)
	}
	return affected > 0, nil
}

// UpsertSyncedModels adds upstream models that are not configured yet.
func UpsertSyncedModels(ctx context.Context, conn *sql.DB, providerID int64, modelIDs []string) (int, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("store: sync models: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO models (provider_id, model_id, modality, is_enabled)
		VALUES (?, ?, 'chat', 1)
		ON CONFLICT(provider_id, model_id) DO NOTHING
	`)
	if err != nil {
		return 0, fmt.Errorf("store: prepare model sync: %w", err)
	}
	defer stmt.Close()

	added := 0
	for _, modelID := range modelIDs {
		modelID = strings.TrimSpace(modelID)
		if modelID == "" {
			continue
		}
		result, err := stmt.ExecContext(ctx, providerID, modelID)
		if err != nil {
			return 0, fmt.Errorf("store: sync model %q: %w", modelID, err)
		}
		if affected, _ := result.RowsAffected(); affected > 0 {
			added++
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("store: commit model sync: %w", err)
	}
	return added, nil
}
