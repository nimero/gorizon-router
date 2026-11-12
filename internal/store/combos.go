package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"gorizon-router/internal/domain"
)

type comboTargetJSON struct {
	Model  string `json:"model"`
	Weight int    `json:"weight"`
}

func loadCombos(ctx context.Context, conn *sql.DB) ([]domain.Combo, error) {
	rows, err := conn.QueryContext(ctx, `SELECT id, name, strategy, targets_json FROM combos`)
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
		)
		if err := rows.Scan(&c.ID, &c.Name, &strategy, &targetsJSON); err != nil {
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
		combos = append(combos, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate combos: %w", err)
	}
	return combos, nil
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
		targets = append(targets, domain.ComboTarget{Model: t.Model, Weight: weight})
	}
	return targets, nil
}
