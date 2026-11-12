package store_test

import (
	"context"
	"testing"

	"gorizon-router/internal/cache"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/store"
)

func TestLoadCombo(t *testing.T) {
	conn := migrate(t)
	ctx := context.Background()

	exec(t, conn, `INSERT INTO combos (id, name, strategy, targets_json) VALUES (1, 'smart', 'fallback', '[{"model":"a","weight":3},{"model":"b"}]')`)

	snap, err := store.LoadSnapshot(ctx, conn)
	if err != nil {
		t.Fatalf("LoadSnapshot: %v", err)
	}

	c := cache.New()
	c.Replace(snap)
	combo, ok := c.Combo("smart")
	if !ok {
		t.Fatal("combo smart missing")
	}
	if combo.Strategy != domain.ComboFallback {
		t.Errorf("strategy = %s, want fallback", combo.Strategy)
	}
	want := []domain.ComboTarget{{Model: "a", Weight: 3}, {Model: "b", Weight: 1}}
	if len(combo.Targets) != len(want) || combo.Targets[0] != want[0] || combo.Targets[1] != want[1] {
		t.Errorf("targets = %v, want %v", combo.Targets, want)
	}
}

func TestLoadComboRejectsBrokenTargets(t *testing.T) {
	conn := migrate(t)
	ctx := context.Background()

	exec(t, conn, `INSERT INTO combos (id, name, strategy, targets_json) VALUES (1, 'smart', 'fallback', '[{"weight":1}]')`)

	if _, err := store.LoadSnapshot(ctx, conn); err == nil {
		t.Fatal("LoadSnapshot succeeded with a target without a model, want error")
	}
}

func TestLoadComboConditionalConfig(t *testing.T) {
	conn := migrate(t)
	ctx := context.Background()

	exec(t, conn, `
		INSERT INTO combos (id, name, strategy, targets_json, config_json)
		VALUES (1, 'cond', 'conditional', '[{"model":"short"},{"model":"long"}]',
		        '{"context_threshold":15000,"long_context_model":"long","image_model":"short"}')
	`)

	snap, err := store.LoadSnapshot(ctx, conn)
	if err != nil {
		t.Fatalf("LoadSnapshot: %v", err)
	}
	c := cache.New()
	c.Replace(snap)
	combo, _ := c.Combo("cond")
	want := domain.ComboConfig{ContextThreshold: 15000, LongContextModel: "long", ImageModel: "short"}
	if combo.Config != want {
		t.Errorf("config = %+v, want %+v", combo.Config, want)
	}
}

func TestLoadComboRejectsUnknownConditionModel(t *testing.T) {
	conn := migrate(t)
	ctx := context.Background()

	exec(t, conn, `
		INSERT INTO combos (id, name, strategy, targets_json, config_json)
		VALUES (1, 'cond', 'conditional', '[{"model":"short"}]',
		        '{"long_context_model":"typo"}')
	`)

	if _, err := store.LoadSnapshot(ctx, conn); err == nil {
		t.Fatal("LoadSnapshot accepted a condition referencing a missing target, want error")
	}
}
