package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"gorizon-router/internal/domain"
)

// ComboInput is one combo row from the pipeline editor.
type ComboInput struct {
	Name     string
	Strategy domain.ComboStrategy
	Targets  []domain.ComboTarget
	Config   domain.ComboConfig
}

func validateComboInput(in ComboInput) error {
	if strings.TrimSpace(in.Name) == "" {
		return fmt.Errorf("combo name is required")
	}
	if _, err := domain.ParseComboStrategy(string(in.Strategy)); err != nil {
		return err
	}
	if len(in.Targets) == 0 {
		return fmt.Errorf("a combo needs at least one target")
	}
	known := make(map[string]bool, len(in.Targets))
	for i := range in.Targets {
		in.Targets[i].Model = strings.TrimSpace(in.Targets[i].Model)
		if in.Targets[i].Model == "" {
			return fmt.Errorf("every target needs a model")
		}
		if in.Targets[i].ProviderID < 0 {
			return fmt.Errorf("target %q has an invalid provider id", in.Targets[i].Model)
		}
		if in.Targets[i].Weight <= 0 {
			in.Targets[i].Weight = 1
		}
		if err := validateFailover(in.Targets[i].TimeoutSeconds, in.Targets[i].Retries); err != nil {
			return fmt.Errorf("target %q: %w", in.Targets[i].Model, err)
		}
		known[in.Targets[i].Model] = true
	}
	if in.Config.ContextThreshold < 0 {
		return fmt.Errorf("context threshold must not be negative")
	}
	if err := validateFailover(in.Config.FirstByteSeconds, in.Config.Retries); err != nil {
		return err
	}
	for field, model := range map[string]string{
		"long_context_model": in.Config.LongContextModel,
		"image_model":        in.Config.ImageModel,
	} {
		if model != "" && !known[model] {
			return fmt.Errorf("%s %q is not a combo target", field, model)
		}
	}
	return nil
}

func validateFailover(timeoutSeconds, retries int) error {
	if timeoutSeconds < 0 || timeoutSeconds > domain.MaxFirstByteSeconds {
		return fmt.Errorf("timeout must be from 0 to %d seconds", domain.MaxFirstByteSeconds)
	}
	if retries < 0 || retries > domain.MaxRetries {
		return fmt.Errorf("retries must be from 0 to %d", domain.MaxRetries)
	}
	return nil
}

func comboJSON(in ComboInput) (string, any, error) {
	targets := make([]comboTargetJSON, 0, len(in.Targets))
	for _, target := range in.Targets {
		targets = append(targets, comboTargetJSON{
			Model: target.Model, ProviderID: target.ProviderID, Weight: target.Weight,
			Timeout: target.TimeoutSeconds, Retries: target.Retries,
		})
	}
	rawTargets, err := json.Marshal(targets)
	if err != nil {
		return "", nil, fmt.Errorf("store: encode combo targets: %w", err)
	}
	if in.Config == (domain.ComboConfig{}) {
		return string(rawTargets), nil, nil
	}
	rawConfig, err := json.Marshal(in.Config)
	if err != nil {
		return "", nil, fmt.Errorf("store: encode combo config: %w", err)
	}
	return string(rawTargets), string(rawConfig), nil
}

// CreateCombo inserts one combo and returns its id.
func CreateCombo(ctx context.Context, conn *sql.DB, in ComboInput) (int64, error) {
	if err := validateComboInput(in); err != nil {
		return 0, fmt.Errorf("store: create combo: %w", err)
	}
	targets, config, err := comboJSON(in)
	if err != nil {
		return 0, err
	}
	result, err := conn.ExecContext(ctx, `
		INSERT INTO combos (name, strategy, targets_json, config_json)
		VALUES (?, ?, ?, ?)
	`, in.Name, string(in.Strategy), targets, config)
	if err != nil {
		return 0, fmt.Errorf("store: insert combo: %w", err)
	}
	return result.LastInsertId()
}

func UpdateCombo(ctx context.Context, conn *sql.DB, id int64, in ComboInput) (bool, error) {
	if err := validateComboInput(in); err != nil {
		return false, fmt.Errorf("store: update combo: %w", err)
	}
	targets, config, err := comboJSON(in)
	if err != nil {
		return false, err
	}
	result, err := conn.ExecContext(ctx, `
		UPDATE combos SET name = ?, strategy = ?, targets_json = ?, config_json = ?
		WHERE id = ?
	`, in.Name, string(in.Strategy), targets, config, id)
	if err != nil {
		return false, fmt.Errorf("store: update combo: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: update combo rows: %w", err)
	}
	return affected > 0, nil
}

func DeleteCombo(ctx context.Context, conn *sql.DB, id int64) (bool, error) {
	result, err := conn.ExecContext(ctx, `DELETE FROM combos WHERE id = ?`, id)
	if err != nil {
		return false, fmt.Errorf("store: delete combo: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: delete combo rows: %w", err)
	}
	return affected > 0, nil
}
