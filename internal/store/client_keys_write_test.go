package store_test

import (
	"context"
	"database/sql"
	"testing"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/store"
)

func TestClientKeyCRUD(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()

	id, err := store.CreateClientKey(ctx, conn, store.ClientKeyInput{
		Name: "app", KeyHash: "hash-1", KeyPrefix: "sk-grzn-app",
		AllowedModels: []string{"gpt-4o", "smart-chat"},
		RPMLimit:      60, TPMLimit: 100000, BudgetLimit: 25,
		ResetPeriod: domain.ResetMonthly, CacheEnabled: true, Active: true,
	})
	if err != nil {
		t.Fatalf("CreateClientKey: %v", err)
	}
	var name, hash, prefix, reset string
	var allowed sql.NullString
	var cache, active int
	if err := conn.QueryRow(`
		SELECT name, key_hash, key_prefix, allowed_models_json, reset_period, cache_enabled, is_active
		FROM client_keys WHERE id = ?
	`, id).Scan(&name, &hash, &prefix, &allowed, &reset, &cache, &active); err != nil {
		t.Fatalf("read client key: %v", err)
	}
	if name != "app" || hash != "hash-1" || prefix != "sk-grzn-app" || reset != "monthly" || cache != 1 || active != 1 {
		t.Errorf("key = %s %s %s %s %d %d", name, hash, prefix, reset, cache, active)
	}
	if !allowed.Valid || allowed.String != `["gpt-4o","smart-chat"]` {
		t.Errorf("allowed = %v", allowed)
	}

	updated, err := store.UpdateClientKey(ctx, conn, id, store.ClientKeyInput{
		Name: "app-renamed", RPMLimit: 120, ResetPeriod: domain.ResetNever,
		CacheEnabled: false, Active: false,
	})
	if err != nil || !updated {
		t.Fatalf("UpdateClientKey = %v, %v", updated, err)
	}
	if err := conn.QueryRow(`
		SELECT name, key_hash, allowed_models_json, rpm_limit, reset_period, cache_enabled, is_active
		FROM client_keys WHERE id = ?
	`, id).Scan(&name, &hash, &allowed, new(int64), &reset, &cache, &active); err != nil {
		t.Fatalf("read updated client key: %v", err)
	}
	if name != "app-renamed" || hash != "hash-1" || allowed.Valid || reset != "never" || cache != 0 || active != 0 {
		t.Errorf("updated key = %s %s %v %s %d %d", name, hash, allowed, reset, cache, active)
	}

	if deleted, err := store.DeleteClientKey(ctx, conn, id); err != nil || !deleted {
		t.Errorf("DeleteClientKey = %v, %v", deleted, err)
	}
}
