package store_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/store"
)

func TestProviderCRUDAndInlinePatch(t *testing.T) {
	conn := logDB(t)
	exec(t, conn, `INSERT INTO proxy_pools (id, name, strategy) VALUES (1, 'main', 'round_robin')`)
	ctx := context.Background()

	id, err := store.CreateProvider(ctx, conn, store.ProviderInput{
		Name:           "openai",
		Type:           "openai",
		BaseURL:        "https://api.openai.com/",
		ProxyPoolID:    ptrInt64(1),
		KillSwitch:     true,
		KeyRotation:    domain.RotationFailover,
		AutoSyncModels: true,
		Enabled:        true,
		AuthScheme:     domain.AuthBearer,
	})
	if err != nil {
		t.Fatalf("CreateProvider: %v", err)
	}
	if id <= 0 {
		t.Fatalf("id = %d", id)
	}

	var name, baseURL, rotation, headers string
	var kill, enabled int
	var pool sql.NullInt64
	if err := conn.QueryRow(`
		SELECT name, base_url, key_rotation_strategy, custom_headers_json, kill_switch, is_enabled, proxy_pool_id
		FROM providers WHERE id = ?
	`, id).Scan(&name, &baseURL, &rotation, &headers, &kill, &enabled, &pool); err != nil {
		t.Fatalf("read provider: %v", err)
	}
	if name != "openai" || baseURL != "https://api.openai.com" || rotation != "failover" || kill != 1 || enabled != 1 || !pool.Valid {
		t.Errorf("provider row = %s %s %s %d %d %v", name, baseURL, rotation, kill, enabled, pool)
	}
	if headers != `{"auth_scheme":"bearer"}` {
		t.Errorf("headers = %s", headers)
	}

	off, rr := false, domain.RotationLeastUsed
	updated, err := store.PatchProvider(ctx, conn, id, store.ProviderPatch{
		Enabled:     &off,
		KillSwitch:  &off,
		KeyRotation: &rr,
		ProxyPoolID: ptrInt64(0),
	})
	if err != nil || !updated {
		t.Fatalf("PatchProvider = %v, %v", updated, err)
	}
	if err := conn.QueryRow(`
		SELECT key_rotation_strategy, kill_switch, is_enabled, proxy_pool_id FROM providers WHERE id = ?
	`, id).Scan(&rotation, &kill, &enabled, &pool); err != nil {
		t.Fatalf("read patched provider: %v", err)
	}
	if rotation != "least_used" || kill != 0 || enabled != 0 || pool.Valid {
		t.Errorf("patched = %s %d %d %v", rotation, kill, enabled, pool)
	}

	full, err := store.UpdateProvider(ctx, conn, id, store.ProviderInput{
		Name:        "openai-main",
		Type:        "openai",
		BaseURL:     "https://api.openai.com",
		KeyRotation: domain.RotationRoundRobin,
		Enabled:     true,
		AuthScheme:  domain.AuthXAPIKey,
	})
	if err != nil || !full {
		t.Fatalf("UpdateProvider = %v, %v", full, err)
	}
	if err := conn.QueryRow(`SELECT name, custom_headers_json FROM providers WHERE id = ?`, id).Scan(&name, &headers); err != nil {
		t.Fatalf("read updated provider: %v", err)
	}
	if name != "openai-main" || headers != `{"auth_scheme":"x-api-key"}` {
		t.Errorf("updated = %s %s", name, headers)
	}

	exec(t, conn, `INSERT INTO provider_keys (provider_id, name, api_key_or_token) VALUES (?, 'k', 'sk')`, id)
	exec(t, conn, `INSERT INTO models (provider_id, model_id, modality) VALUES (?, 'm', 'chat')`, id)
	deleted, err := store.DeleteProvider(ctx, conn, id)
	if err != nil || !deleted {
		t.Fatalf("DeleteProvider = %v, %v", deleted, err)
	}
	var keys, models int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM provider_keys WHERE provider_id = ?`, id).Scan(&keys); err != nil {
		t.Fatalf("count keys: %v", err)
	}
	if err := conn.QueryRow(`SELECT COUNT(*) FROM models WHERE provider_id = ?`, id).Scan(&models); err != nil {
		t.Fatalf("count models: %v", err)
	}
	if keys != 0 || models != 0 {
		t.Errorf("cascade left %d keys / %d models", keys, models)
	}
}

func TestKillSwitchRequiresAProxyPool(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	exec(t, conn, `INSERT INTO proxy_pools (id, name, strategy) VALUES (1, 'main', 'round_robin')`)

	_, err := store.CreateProvider(ctx, conn, store.ProviderInput{
		Name: "unsafe", Type: "custom", BaseURL: "https://example.com",
		KillSwitch: true, KeyRotation: domain.RotationRoundRobin, Enabled: true,
	})
	if !errors.Is(err, store.ErrKillSwitchRequiresPool) {
		t.Fatalf("create without pool = %v, want ErrKillSwitchRequiresPool", err)
	}

	id, err := store.CreateProvider(ctx, conn, store.ProviderInput{
		Name: "safe", Type: "custom", BaseURL: "https://example.com",
		ProxyPoolID: ptrInt64(1), KillSwitch: true, KeyRotation: domain.RotationRoundRobin, Enabled: true,
	})
	if err != nil {
		t.Fatalf("create with pool: %v", err)
	}

	on := true
	clear := int64(0)
	if _, err := store.PatchProvider(ctx, conn, id, store.ProviderPatch{KillSwitch: &on, ProxyPoolID: &clear}); !errors.Is(err, store.ErrKillSwitchRequiresPool) {
		t.Fatalf("patch clear pool while armed = %v, want ErrKillSwitchRequiresPool", err)
	}
	off := false
	if updated, err := store.PatchProvider(ctx, conn, id, store.ProviderPatch{KillSwitch: &off, ProxyPoolID: &clear}); err != nil || !updated {
		t.Fatalf("patch disarm and clear = %v, %v", updated, err)
	}
}

func TestCreateProviderRejectsBadBaseURL(t *testing.T) {
	conn := logDB(t)
	_, err := store.CreateProvider(context.Background(), conn, store.ProviderInput{
		Name: "bad", Type: "custom", BaseURL: "not-a-url", KeyRotation: domain.RotationRoundRobin,
	})
	if err == nil {
		t.Fatal("CreateProvider accepted a bad base URL")
	}
}

func ptrInt64(v int64) *int64 { return &v }
