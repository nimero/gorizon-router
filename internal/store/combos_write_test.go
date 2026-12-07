package store_test

import (
	"context"
	"testing"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/store"
)

func TestComboCRUDAndConditionalValidation(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()

	id, err := store.CreateCombo(ctx, conn, store.ComboInput{
		Name:     "smart",
		Strategy: domain.ComboFallback,
		Targets: []domain.ComboTarget{
			{Model: "gpt-4o", Weight: 2},
			{Model: "deepseek-chat"},
		},
	})
	if err != nil {
		t.Fatalf("CreateCombo: %v", err)
	}
	var name, strategy, targets string
	if err := conn.QueryRow(`SELECT name, strategy, targets_json FROM combos WHERE id = ?`, id).
		Scan(&name, &strategy, &targets); err != nil {
		t.Fatalf("read combo: %v", err)
	}
	if name != "smart" || strategy != "fallback" || targets == "" {
		t.Errorf("combo = %s %s %s", name, strategy, targets)
	}

	updated, err := store.UpdateCombo(ctx, conn, id, store.ComboInput{
		Name:     "smart",
		Strategy: domain.ComboConditional,
		Targets: []domain.ComboTarget{
			{Model: "gpt-4o", Weight: 1},
			{Model: "deepseek-chat", Weight: 1},
		},
		Config: domain.ComboConfig{ContextThreshold: 64000, LongContextModel: "deepseek-chat"},
	})
	if err != nil || !updated {
		t.Fatalf("UpdateCombo = %v, %v", updated, err)
	}
	var config string
	if err := conn.QueryRow(`SELECT strategy, config_json FROM combos WHERE id = ?`, id).Scan(&strategy, &config); err != nil {
		t.Fatalf("read updated combo: %v", err)
	}
	if strategy != "conditional" || config == "" {
		t.Errorf("updated combo = %s %s", strategy, config)
	}

	missing := store.ComboInput{
		Name: "bad", Strategy: domain.ComboConditional,
		Targets: []domain.ComboTarget{{Model: "gpt-4o", Weight: 1}},
		Config:  domain.ComboConfig{LongContextModel: "missing"},
	}
	if _, err := store.CreateCombo(ctx, conn, missing); err == nil {
		t.Error("CreateCombo accepted a condition outside its targets")
	}

	if deleted, err := store.DeleteCombo(ctx, conn, id); err != nil || !deleted {
		t.Errorf("DeleteCombo = %v, %v", deleted, err)
	}
}

func TestComboKeepsTargetProvider(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()

	id, err := store.CreateCombo(ctx, conn, store.ComboInput{
		Name:     "pinned",
		Strategy: domain.ComboFallback,
		Targets: []domain.ComboTarget{
			{Model: "shared", ProviderID: 3, Weight: 1},
			{Model: "shared", ProviderID: 2, Weight: 1},
		},
	})
	if err != nil {
		t.Fatalf("CreateCombo: %v", err)
	}
	var targets string
	if err := conn.QueryRow(`SELECT targets_json FROM combos WHERE id = ?`, id).Scan(&targets); err != nil {
		t.Fatalf("read combo: %v", err)
	}
	want := `[{"model":"shared","provider_id":3,"weight":1},{"model":"shared","provider_id":2,"weight":1}]`
	if targets != want {
		t.Errorf("targets_json = %s, want %s", targets, want)
	}

	if _, err := store.CreateCombo(ctx, conn, store.ComboInput{
		Name:     "broken",
		Strategy: domain.ComboFallback,
		Targets:  []domain.ComboTarget{{Model: "shared", ProviderID: -1}},
	}); err == nil {
		t.Error("negative provider id was accepted")
	}
}
