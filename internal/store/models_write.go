package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gorizon-router/internal/domain"
)

// ModelInput is one model row from the provider accordion.
type ModelInput struct {
	ModelID       string
	Alias         string
	Modality      domain.Modality
	Modalities    []domain.Modality
	InputPrice    float64
	OutputPrice   float64
	Currency      string
	ContextLength int
	Enabled       bool
	Upstream      domain.UpstreamConfig
}

func (in ModelInput) upstreamJSON() (any, error) {
	if in.Upstream.Empty() {
		return nil, nil
	}
	if err := in.Upstream.Validate(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(in.Upstream)
	if err != nil {
		return nil, fmt.Errorf("store: encode upstream config: %w", err)
	}
	return string(raw), nil
}

func prepareModelInput(in *ModelInput) error {
	if strings.TrimSpace(in.ModelID) == "" {
		return fmt.Errorf("model id is required")
	}
	normalized, err := domain.NormalizeModalities(in.Modalities)
	if err != nil {
		return err
	}
	if len(normalized) == 0 {
		if !in.Modality.Valid() {
			return fmt.Errorf("select at least one modality")
		}
		normalized = []domain.Modality{in.Modality}
	}
	primary := in.Modality
	if !primary.Valid() || !containsModality(normalized, primary) {
		primary = normalized[0]
	}
	in.Modality = primary
	in.Modalities = normalized
	if in.InputPrice < 0 || in.OutputPrice < 0 {
		return fmt.Errorf("model prices must not be negative")
	}
	if in.ContextLength < 0 {
		return fmt.Errorf("context length must not be negative")
	}
	in.Currency = domain.NormalizeCurrency(in.Currency)
	if !domain.ValidCurrency(in.Currency) {
		return ErrInvalidCurrency
	}
	return nil
}

func containsModality(mods []domain.Modality, want domain.Modality) bool {
	for _, modality := range mods {
		if modality == want {
			return true
		}
	}
	return false
}

// CreateModel inserts one model and returns its id.
func CreateModel(ctx context.Context, conn *sql.DB, providerID int64, in ModelInput) (int64, error) {
	if err := prepareModelInput(&in); err != nil {
		return 0, fmt.Errorf("store: create model: %w", err)
	}
	modalities, err := domain.EncodeModalities(in.Modalities)
	if err != nil {
		return 0, fmt.Errorf("store: create model: %w", err)
	}
	upstream, err := in.upstreamJSON()
	if err != nil {
		return 0, err
	}
	result, err := conn.ExecContext(ctx, `
		INSERT INTO models (provider_id, model_id, alias, modality, modalities_json, input_price, output_price, currency, context_length, is_enabled, upstream_config_json, price_source)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'manual')
	`, providerID, in.ModelID, nullString(in.Alias), string(in.Modality), modalities, in.InputPrice, in.OutputPrice,
		in.Currency, in.ContextLength, boolInt(in.Enabled), upstream)
	if err != nil {
		return 0, fmt.Errorf("store: insert model: %w", err)
	}
	return result.LastInsertId()
}

func UpdateModel(ctx context.Context, conn *sql.DB, providerID, modelRowID int64, in ModelInput) (bool, error) {
	if err := prepareModelInput(&in); err != nil {
		return false, fmt.Errorf("store: update model: %w", err)
	}
	modalities, err := domain.EncodeModalities(in.Modalities)
	if err != nil {
		return false, fmt.Errorf("store: update model: %w", err)
	}
	upstream, err := in.upstreamJSON()
	if err != nil {
		return false, err
	}
	result, err := conn.ExecContext(ctx, `
		UPDATE models SET
			model_id = ?, alias = ?, modality = ?, modalities_json = ?, input_price = ?, output_price = ?,
			currency = ?, context_length = ?, is_enabled = ?, upstream_config_json = ?, price_source = 'manual'
		WHERE id = ? AND provider_id = ?
	`, in.ModelID, nullString(in.Alias), string(in.Modality), modalities, in.InputPrice, in.OutputPrice,
		in.Currency, in.ContextLength, boolInt(in.Enabled), upstream, modelRowID, providerID)
	if err != nil {
		return false, fmt.Errorf("store: update model: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: update model rows: %w", err)
	}
	return affected > 0, nil
}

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

// modelModalities prefers the stored set and falls back to the legacy single
// modality for rows written before the migration.
func modelModalities(primary string, raw sql.NullString) []domain.Modality {
	if raw.Valid && strings.TrimSpace(raw.String) != "" {
		if mods, err := domain.DecodeModalities(raw.String); err == nil && len(mods) > 0 {
			return mods
		}
	}
	if modality, err := domain.ParseModality(primary); err == nil {
		return []domain.Modality{modality}
	}
	return nil
}

// SyncedModel is one upstream entry with the modalities the provider exposed.
type SyncedModel struct {
	ModelID    string
	Modalities []domain.Modality
	// ModalitiesExplicit is true when the upstream said what the model does;
	// otherwise Modalities holds only the chat default.
	ModalitiesExplicit bool
	// Input and Output are the upstream's own modality names, such as text or image.
	Input         []string
	Output        []string
	InputPrice    float64
	OutputPrice   float64
	ContextLength int
}

// UpstreamIO is the input and output modality set stored for display.
type UpstreamIO struct {
	In  []string `json:"in,omitempty"`
	Out []string `json:"out,omitempty"`
}

func encodeUpstreamIO(model SyncedModel) string {
	if len(model.Input) == 0 && len(model.Output) == 0 {
		return ""
	}
	raw, err := json.Marshal(UpstreamIO{In: model.Input, Out: model.Output})
	if err != nil {
		return ""
	}
	return string(raw)
}

// SyncResult reports the outcome of one model synchronization.
type SyncResult struct {
	Added   int
	Updated int
	// Missing lists configured models the upstream no longer returns.
	Missing []string
}

// UpsertSyncedModels adds upstream models that are not configured yet and
// refreshes empty metadata on rows previously synced from upstream.
func UpsertSyncedModels(ctx context.Context, conn *sql.DB, providerID int64, models []SyncedModel) (int, error) {
	result, err := SyncModels(ctx, conn, providerID, models, false)
	return result.Added, err
}

// SyncModels never erases a value or touches currency. Full mode overwrites prices,
// context and modalities, except prices set by hand.
func SyncModels(ctx context.Context, conn *sql.DB, providerID int64, models []SyncedModel, full bool) (SyncResult, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return SyncResult{}, fmt.Errorf("store: sync models: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO models (provider_id, model_id, modality, modalities_json, input_price, output_price, currency, context_length, is_enabled, price_source, upstream_io_json)
		VALUES (?, ?, ?, ?, ?, ?, '', ?, 1, 'sync', ?)
		ON CONFLICT(provider_id, model_id) DO NOTHING
	`)
	if err != nil {
		return SyncResult{}, fmt.Errorf("store: prepare model sync: %w", err)
	}
	defer stmt.Close()

	modalityRefresh, err := tx.PrepareContext(ctx, `
		UPDATE models
		SET modality = ?, modalities_json = ?
		WHERE provider_id = ? AND model_id = ?
		  AND price_source = 'sync'
		  AND (modalities_json IS NULL OR modalities_json = '' OR modalities_json = '["chat"]')
	`)
	if err != nil {
		return SyncResult{}, fmt.Errorf("store: prepare modality refresh: %w", err)
	}
	defer modalityRefresh.Close()

	priceRefresh, err := tx.PrepareContext(ctx, `
		UPDATE models
		SET input_price = CASE WHEN input_price = 0 AND ? > 0 THEN ? ELSE input_price END,
		    output_price = CASE WHEN output_price = 0 AND ? > 0 THEN ? ELSE output_price END,
		    context_length = CASE WHEN (context_length IS NULL OR context_length = 0) AND ? > 0 THEN ? ELSE context_length END
		WHERE provider_id = ? AND model_id = ?
		  AND price_source = 'sync'
	`)
	if err != nil {
		return SyncResult{}, fmt.Errorf("store: prepare price refresh: %w", err)
	}
	defer priceRefresh.Close()

	fullRefresh, err := tx.PrepareContext(ctx, `
		UPDATE models
		SET input_price = CASE WHEN price_source = 'manual' THEN input_price
		                       WHEN ? > 0 THEN ? ELSE input_price END,
		    output_price = CASE WHEN price_source = 'manual' THEN output_price
		                        WHEN ? > 0 THEN ? ELSE output_price END,
		    context_length = CASE WHEN ? > 0 THEN ? ELSE context_length END,
		    modality = CASE WHEN (? AND price_source != 'manual') OR modalities_json IS NULL OR modalities_json = '' OR modalities_json = '["chat"]'
		                    THEN ? ELSE modality END,
		    modalities_json = CASE WHEN (? AND price_source != 'manual') OR modalities_json IS NULL OR modalities_json = '' OR modalities_json = '["chat"]'
		                           THEN ? ELSE modalities_json END,
		    price_source = CASE WHEN price_source = 'manual' THEN 'manual'
		                        WHEN ? > 0 OR ? > 0 THEN 'sync' ELSE price_source END
		WHERE provider_id = ? AND model_id = ?
	`)
	if err != nil {
		return SyncResult{}, fmt.Errorf("store: prepare full refresh: %w", err)
	}
	defer fullRefresh.Close()

	ioRefresh, err := tx.PrepareContext(ctx, `
		UPDATE models SET upstream_io_json = ?
		WHERE provider_id = ? AND model_id = ? AND ? != ''
	`)
	if err != nil {
		return SyncResult{}, fmt.Errorf("store: prepare io refresh: %w", err)
	}
	defer ioRefresh.Close()

	result := SyncResult{}
	listed := make(map[string]bool, len(models))
	for _, model := range models {
		modelID := strings.TrimSpace(model.ModelID)
		if modelID == "" {
			continue
		}
		normalized, err := domain.NormalizeModalities(model.Modalities)
		if err != nil {
			return SyncResult{}, fmt.Errorf("store: sync model %q: %w", modelID, err)
		}
		if len(normalized) == 0 {
			normalized = []domain.Modality{domain.ModalityChat}
		}
		encoded, err := domain.EncodeModalities(normalized)
		if err != nil {
			return SyncResult{}, fmt.Errorf("store: sync model %q: %w", modelID, err)
		}
		inputPrice := model.InputPrice
		if inputPrice < 0 {
			inputPrice = 0
		}
		outputPrice := model.OutputPrice
		if outputPrice < 0 {
			outputPrice = 0
		}
		contextLength := model.ContextLength
		if contextLength < 0 {
			contextLength = 0
		}
		var contextValue any
		if contextLength > 0 {
			contextValue = contextLength
		}
		listed[modelID] = true
		upstreamIO := encodeUpstreamIO(model)
		insert, err := stmt.ExecContext(ctx, providerID, modelID, string(normalized[0]), encoded,
			inputPrice, outputPrice, contextValue, nullIfEmpty(upstreamIO))
		if err != nil {
			return SyncResult{}, fmt.Errorf("store: sync model %q: %w", modelID, err)
		}
		if affected, _ := insert.RowsAffected(); affected > 0 {
			result.Added++
			continue
		}
		if _, err := ioRefresh.ExecContext(ctx, upstreamIO, providerID, modelID, upstreamIO); err != nil {
			return SyncResult{}, fmt.Errorf("store: refresh io for %q: %w", modelID, err)
		}
		if full {
			updated, err := fullRefresh.ExecContext(ctx,
				inputPrice, inputPrice, outputPrice, outputPrice, contextLength, contextLength,
				model.ModalitiesExplicit, string(normalized[0]), model.ModalitiesExplicit, encoded, inputPrice, outputPrice,
				providerID, modelID)
			if err != nil {
				return SyncResult{}, fmt.Errorf("store: full sync %q: %w", modelID, err)
			}
			if affected, _ := updated.RowsAffected(); affected > 0 {
				result.Updated++
			}
			continue
		}
		modalitiesUpdated, err := modalityRefresh.ExecContext(ctx, string(normalized[0]), encoded, providerID, modelID)
		if err != nil {
			return SyncResult{}, fmt.Errorf("store: refresh modalities for %q: %w", modelID, err)
		}
		pricesUpdated, err := priceRefresh.ExecContext(ctx,
			inputPrice, inputPrice, outputPrice, outputPrice, contextLength, contextLength,
			providerID, modelID)
		if err != nil {
			return SyncResult{}, fmt.Errorf("store: refresh price for %q: %w", modelID, err)
		}
		if affected, _ := modalitiesUpdated.RowsAffected(); affected > 0 {
			result.Updated++
		} else if affected, _ := pricesUpdated.RowsAffected(); affected > 0 {
			result.Updated++
		}
	}
	if len(listed) > 0 {
		missing, err := markMissingModels(ctx, tx, providerID, listed)
		if err != nil {
			return SyncResult{}, err
		}
		result.Missing = missing
	}
	if err := tx.Commit(); err != nil {
		return SyncResult{}, fmt.Errorf("store: commit model sync: %w", err)
	}
	return result, nil
}

func nullIfEmpty(value string) any {
	if value == "" {
		return nil
	}
	return value
}

// markMissingModels flags configured models the upstream list omits and
// clears the flag on those it returns.
func markMissingModels(ctx context.Context, tx *sql.Tx, providerID int64, listed map[string]bool) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, model_id, upstream_missing FROM models WHERE provider_id = ?`, providerID)
	if err != nil {
		return nil, fmt.Errorf("store: list models for sync: %w", err)
	}
	type flag struct {
		id      int64
		missing bool
	}
	var flags []flag
	var missing []string
	for rows.Next() {
		var (
			id      int64
			modelID string
			stored  int
		)
		if err := rows.Scan(&id, &modelID, &stored); err != nil {
			rows.Close()
			return nil, fmt.Errorf("store: scan model for sync: %w", err)
		}
		absent := !listed[modelID]
		if absent {
			missing = append(missing, modelID)
		}
		if absent != (stored == 1) {
			flags = append(flags, flag{id: id, missing: absent})
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("store: iterate models for sync: %w", err)
	}
	rows.Close()
	for _, f := range flags {
		value := 0
		if f.missing {
			value = 1
		}
		if _, err := tx.ExecContext(ctx, `UPDATE models SET upstream_missing = ? WHERE id = ?`, value, f.id); err != nil {
			return nil, fmt.Errorf("store: flag missing model: %w", err)
		}
	}
	return missing, nil
}

// DeleteProviderModels removes every model of a provider, or only those the
// upstream stopped listing. It reports how many rows went.
func DeleteProviderModels(ctx context.Context, conn *sql.DB, providerID int64, onlyMissing bool) (int64, error) {
	query := `DELETE FROM models WHERE provider_id = ?`
	if onlyMissing {
		query += ` AND upstream_missing = 1`
	}
	result, err := conn.ExecContext(ctx, query, providerID)
	if err != nil {
		return 0, fmt.Errorf("store: delete provider models: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("store: delete provider models rows: %w", err)
	}
	return affected, nil
}

// ErrProviderNotFound reports an id no provider owns.
var ErrProviderNotFound = errors.New("provider not found")

// ResetProviderModelsCurrency clears stored model currencies so they inherit
// the provider or base currency. Scope "sync" keeps manual overrides.
func ResetProviderModelsCurrency(ctx context.Context, conn *sql.DB, providerID int64, scope string) (int64, error) {
	query := `UPDATE models SET currency = '' WHERE provider_id = ?`
	switch scope {
	case "all":
	case "sync":
		query += ` AND price_source = 'sync'`
	default:
		return 0, fmt.Errorf("currency reset scope must be all or sync")
	}
	var exists int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM providers WHERE id = ?`, providerID).Scan(&exists); err != nil {
		return 0, fmt.Errorf("store: check provider: %w", err)
	}
	if exists == 0 {
		return 0, ErrProviderNotFound
	}
	result, err := conn.ExecContext(ctx, query, providerID)
	if err != nil {
		return 0, fmt.Errorf("store: reset model currency: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("store: reset model currency rows: %w", err)
	}
	return affected, nil
}
