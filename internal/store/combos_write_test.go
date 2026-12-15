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

func TestComboFailoverSettingsRoundTripAndAreBounded(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	input := store.ComboInput{
		Name:     "slow",
		Strategy: domain.ComboFallback,
		Targets: []domain.ComboTarget{
			{Model: "a", Weight: 1, TimeoutSeconds: 30, Retries: 2},
			{Model: "b", Weight: 1},
		},
		Config: domain.ComboConfig{FirstByteSeconds: 15, Retries: 1},
	}
	if _, err := store.CreateCombo(ctx, conn, input); err != nil {
		t.Fatalf("CreateCombo: %v", err)
	}
	cfg, err := store.LoadHotConfig(ctx, conn)
	if err != nil || len(cfg.Combos) != 1 {
		t.Fatalf("LoadHotConfig = %d combos, %v", len(cfg.Combos), err)
	}
	combo := cfg.Combos[0]
	if combo.Config.FirstByteSeconds != 15 || combo.Config.Retries != 1 ||
		combo.Targets[0].TimeoutSeconds != 30 || combo.Targets[0].Retries != 2 || combo.Targets[1].TimeoutSeconds != 0 {
		t.Errorf("combo = %+v", combo)
	}

	for name, mutate := range map[string]func(*store.ComboInput){
		"combo retries": func(in *store.ComboInput) { in.Config.Retries = 6 },
		"combo timeout": func(in *store.ComboInput) { in.Config.FirstByteSeconds = 601 },
		"step retries":  func(in *store.ComboInput) { in.Targets[0].Retries = -1 },
		"step timeout":  func(in *store.ComboInput) { in.Targets[0].TimeoutSeconds = 9999 },
	} {
		bad := store.ComboInput{
			Name: "bad-" + name, Strategy: domain.ComboFallback,
			Targets: []domain.ComboTarget{{Model: "a", Weight: 1}},
		}
		mutate(&bad)
		if _, err := store.CreateCombo(ctx, conn, bad); err == nil {
			t.Errorf("%s: want a validation error", name)
		}
	}
}

func TestRoutingSettingsFallBackWhenUnsetOrUnusable(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	empty, err := store.LoadRoutingSettings(ctx, conn)
	if err != nil || empty != (store.RoutingSettings{}) {
		t.Fatalf("empty = %+v, %v", empty, err)
	}
	exec(t, conn, `INSERT INTO settings (key, value) VALUES ('first_byte_timeout_seconds', '20'), ('failover_retries', '2'), ('breaker_failures', 'many'), ('header_timeout_seconds', '99999')`)
	got, err := store.LoadRoutingSettings(ctx, conn)
	if err != nil {
		t.Fatalf("LoadRoutingSettings: %v", err)
	}
	if got.FirstByte.Seconds() != 20 || got.Retries != 2 || got.BreakerFailures != 0 || got.HeaderTimeout != 0 {
		t.Errorf("settings = %+v", got)
	}
	if err := store.ValidateSetting("first_byte_timeout_seconds", "0"); err == nil {
		t.Error("a zero first-byte timeout must be rejected")
	}
	if err := store.ValidateSetting("failover_retries", "6"); err == nil {
		t.Error("more than five retries must be rejected")
	}
}
