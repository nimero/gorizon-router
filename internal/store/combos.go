package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"gorizon-router/internal/domain"
)

type comboTargetJSON struct {
	Model      string `json:"model"`
	ProviderID int64  `json:"provider_id,omitempty"`
	Weight     int    `json:"weight"`
	Timeout    int    `json:"timeout_seconds,omitempty"`
	Retries    int    `json:"retries,omitempty"`
}

func loadCombos(ctx context.Context, conn queryer) ([]domain.Combo, error) {
	rows, err := conn.QueryContext(ctx, `SELECT id, name, strategy, targets_json, config_json FROM combos`)
	if err != nil {
		return nil, fmt.Errorf("store: query combos: %w", err)
	}
	defer rows.Close()

	var combos []domain.Combo
	for rows.Next() {
		var (
			c           domain.Combo
			strategy    string
			targetsJSON string
			configJSON  sql.NullString
		)
		if err := rows.Scan(&c.ID, &c.Name, &strategy, &targetsJSON, &configJSON); err != nil {
			return nil, fmt.Errorf("store: scan combo: %w", err)
		}
		parsed, err := domain.ParseComboStrategy(strategy)
		if err != nil {
			return nil, fmt.Errorf("store: combo %d: %w", c.ID, err)
		}
		c.Strategy = parsed

		targets, err := parseComboTargets(targetsJSON)
		if err != nil {
			return nil, fmt.Errorf("store: combo %d: %w", c.ID, err)
		}
		if len(targets) == 0 {
			return nil, fmt.Errorf("store: combo %d has no targets", c.ID)
		}
		c.Targets = targets
		if configJSON.Valid {
			config, err := parseComboConfig(configJSON.String, targets)
			if err != nil {
				return nil, fmt.Errorf("store: combo %d: %w", c.ID, err)
			}
			c.Config = config
		}
		combos = append(combos, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate combos: %w", err)
	}
	return combos, nil
}

// parseComboConfig decodes config_json and rejects references to models that
// are not among the combo targets: a typo must not silently disable routing.
func parseComboConfig(raw string, targets []domain.ComboTarget) (domain.ComboConfig, error) {
	var cfg domain.ComboConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return domain.ComboConfig{}, fmt.Errorf("parse config_json: %w", err)
	}
	known := make(map[string]bool, len(targets))
	for _, t := range targets {
		known[t.Model] = true
	}
	for field, model := range map[string]string{
		"long_context_model": cfg.LongContextModel,
		"image_model":        cfg.ImageModel,
	} {
		if model != "" && !known[model] {
			return domain.ComboConfig{}, fmt.Errorf("%s %q is not a combo target", field, model)
		}
	}
	return cfg, nil
}

// parseComboTargets decodes [{"model":"x","weight":2}]. A missing weight is 1.
func parseComboTargets(raw string) ([]domain.ComboTarget, error) {
	var decoded []comboTargetJSON
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		return nil, fmt.Errorf("parse targets_json: %w", err)
	}
	targets := make([]domain.ComboTarget, 0, len(decoded))
	for _, t := range decoded {
		weight := t.Weight
		if weight == 0 {
			weight = 1
		}
		if t.Model == "" {
			return nil, fmt.Errorf("target without a model in targets_json")
		}
		if t.ProviderID < 0 {
			return nil, fmt.Errorf("target %q has an invalid provider id", t.Model)
		}
		targets = append(targets, domain.ComboTarget{
			Model: t.Model, ProviderID: t.ProviderID, Weight: weight,
			TimeoutSeconds: t.Timeout, Retries: t.Retries,
		})
	}
	return targets, nil
}
