package store_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"gorizon-router/internal/cache"
	"gorizon-router/internal/db"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/store"
)

func migrate(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return conn
}

func exec(t *testing.T, conn *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := conn.Exec(query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func TestInvalidQuotaDoesNotBlockSnapshotOrAdminList(t *testing.T) {
	conn := migrate(t)
	ctx := context.Background()

	exec(t, conn, `INSERT INTO providers (id, name, type, base_url) VALUES (1, 'p', 'openai', 'https://api.example')`)
	exec(t, conn, `INSERT INTO provider_keys (id, provider_id, name, api_key_or_token, status, quota_config_json)
		VALUES (1, 1, 'broken', 'sk-1', 'active', '{"requests":1,"tokens":0,"window":"-1s"}')`)

	cfg, err := store.LoadHotConfig(ctx, conn)
	if err != nil {
		t.Fatalf("LoadHotConfig with an invalid quota: %v", err)
	}
	if len(cfg.ProviderKeys) != 1 || cfg.ProviderKeys[0].Quota != (domain.QuotaRule{}) {
		t.Errorf("provider keys = %+v, want the invalid quota ignored", cfg.ProviderKeys)
	}

	providers, err := store.ListProviders(ctx, conn)
	if err != nil {
		t.Fatalf("ListProviders with an invalid quota: %v", err)
	}
	if len(providers) != 1 || len(providers[0].Keys) != 1 || providers[0].Keys[0].QuotaRequests != 0 {
		t.Errorf("providers = %+v, want the invalid quota ignored", providers)
	}
}

func TestInvalidClientKeyDoesNotBlockSnapshot(t *testing.T) {
	conn := migrate(t)
	ctx := context.Background()

	exec(t, conn, `INSERT INTO client_keys (id, name, key_hash, key_prefix) VALUES (1, 'good', 'hash-good', 'sk-grzn-good')`)
	exec(t, conn, `INSERT INTO client_keys (id, name, key_hash, key_prefix, allowed_models_json)
		VALUES (2, 'broken', 'hash-broken', 'sk-grzn-broken', 'not-json')`)

	cfg, err := store.LoadHotConfig(ctx, conn)
	if err != nil {
		t.Fatalf("LoadHotConfig with a broken client key: %v", err)
	}
	if cfg.Skipped != 1 {
		t.Errorf("skipped = %d, want 1", cfg.Skipped)
	}
	if len(cfg.ClientKeys) != 1 || cfg.ClientKeys[0].Name != "good" {
		t.Errorf("client keys = %+v, want only the valid key", cfg.ClientKeys)
	}
}

// Only enabled models, every provider key and active client keys reach the snapshot.
func TestLoadSnapshot(t *testing.T) {
	conn := migrate(t)
	ctx := context.Background()

	exec(t, conn, `INSERT INTO providers (id, name, type, base_url, is_enabled, key_rotation_strategy) VALUES (1, 'ds', 'openai', 'https://ds', 1, 'failover')`)
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url, is_enabled) VALUES (2, 'off', 'openai', 'https://off', 0)`)

	exec(t, conn, `INSERT INTO models (id, provider_id, model_id, alias, modality, modalities_json, context_length) VALUES (1, 1, 'deepseek-chat', 'cheap-chat', 'chat', '["chat","image"]', 64000)`)
	exec(t, conn, `INSERT INTO models (id, provider_id, model_id, modality) VALUES (2, 1, 'disabled-model', 'chat')`)
	exec(t, conn, `UPDATE models SET is_enabled = 0 WHERE id = 2`)
	exec(t, conn, `INSERT INTO models (id, provider_id, model_id, modality) VALUES (3, 2, 'model-of-disabled-provider', 'chat')`)

	future := time.Now().Add(time.Hour).Unix()
	lastUsed := time.Now().Add(-10 * time.Minute).Truncate(time.Second)
	exec(t, conn, `INSERT INTO provider_keys (id, provider_id, name, api_key_or_token, status, quota_config_json, last_used_at) VALUES (1, 1, 'main', 'sk-1', 'active', '{"requests":45,"window":"5h"}', ?)`, lastUsed.Unix())
	exec(t, conn, `INSERT INTO provider_keys (id, provider_id, name, api_key_or_token, status, cooldown_until) VALUES (2, 1, 'cooling', 'sk-2', 'cooldown', ?)`, future)
	exec(t, conn, `INSERT INTO provider_keys (id, provider_id, name, api_key_or_token, status) VALUES (3, 2, 'dead', 'sk-3', 'exhausted')`)

	exec(t, conn, `
		INSERT INTO client_keys (id, name, key_hash, key_prefix, allowed_models_json, rpm_limit, budget_limit, budget_used, cache_enabled)
		VALUES (1, 'app', 'hash-app', 'sk-grzn-a', '["cheap-chat"]', 60, 100, 40.5, 1)
	`)
	exec(t, conn, `
		INSERT INTO client_keys (id, name, key_hash, key_prefix, is_active)
		VALUES (2, 'revoked', 'hash-revoked', 'sk-grzn-r', 0)
	`)

	snap, err := store.LoadSnapshot(ctx, conn)
	if err != nil {
		t.Fatalf("LoadSnapshot: %v", err)
	}

	c := cache.New()
	c.Replace(snap)

	models := c.ListModels()
	if len(models) != 1 {
		t.Fatalf("models = %d, want 1 (enabled model of enabled provider)", len(models))
	}
	m := models[0]
	if m.Alias != "cheap-chat" || m.ContextLength != 64000 || m.Modality != domain.ModalityChat {
		t.Errorf("model = %+v", m)
	}
	if len(m.Modalities) != 2 || m.Modalities[0] != domain.ModalityChat || m.Modalities[1] != domain.ModalityImage {
		t.Errorf("modalities = %v", m.Modalities)
	}

	appKey, ok := c.ClientKey("hash-app")
	if !ok {
		t.Fatal("active client key not found")
	}
	if !appKey.CacheEnabled || appKey.RPMLimit != 60 || appKey.BudgetLimit != 100 || appKey.BudgetUsed != 40.5 {
		t.Errorf("client key = %+v", appKey)
	}
	if appKey.BudgetExhausted() {
		t.Error("key at 40.5/100 reported exhausted")
	}
	if _, ok := c.ClientKey("hash-revoked"); ok {
		t.Error("inactive client key found, want absent")
	}

	keys := c.ProviderKeys(1)
	if len(keys) != 2 {
		t.Fatalf("provider 1 keys = %d, want 2", len(keys))
	}
	if keys[0].Status != domain.KeyActive {
		t.Errorf("key 1 status = %s, want active", keys[0].Status)
	}
	if keys[1].Status != domain.KeyCooldown {
		t.Errorf("key 2 status = %s, want cooldown", keys[1].Status)
	}
	if keys[1].CooldownUntil.Unix() != future {
		t.Errorf("key 2 cooldown_until = %v, want %d", keys[1].CooldownUntil, future)
	}
	if keys[0].APIKey.Reveal() != "sk-1" {
		t.Errorf("key 1 APIKey = %q, want sk-1", keys[0].APIKey.Reveal())
	}
	if !keys[0].LastUsedAt.Equal(lastUsed) {
		t.Errorf("key 1 last_used_at = %v, want %v", keys[0].LastUsedAt, lastUsed)
	}
	if want := (domain.QuotaRule{Requests: 45, Window: 5 * time.Hour}); keys[0].Quota != want {
		t.Errorf("key 1 quota = %+v, want %+v", keys[0].Quota, want)
	}
	if p, ok := c.Provider(1); !ok || p.KeyRotation != domain.RotationFailover {
		t.Errorf("provider 1 rotation = %v, want failover", p.KeyRotation)
	}
	if dead := c.ProviderKeys(2); len(dead) != 1 || dead[0].Status != domain.KeyExhausted {
		t.Errorf("provider 2 keys = %v, want the exhausted key", dead)
	}
}

func TestLoadHotConfigSkipsBrokenRows(t *testing.T) {
	conn := migrate(t)
	ctx := context.Background()

	exec(t, conn, `INSERT INTO providers (id, name, type, base_url, compat_json) VALUES (1, 'good', 'openai', 'https://good', '{}')`)
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url, compat_json) VALUES (2, 'broken', 'openai', 'https://broken', '{')`)
	exec(t, conn, `INSERT INTO models (id, provider_id, model_id, modality) VALUES (1, 1, 'good-model', 'chat')`)
	exec(t, conn, `INSERT INTO models (id, provider_id, model_id, modality, upstream_config_json) VALUES (2, 1, 'broken-model', 'chat', '{')`)
	exec(t, conn, `INSERT INTO provider_keys (id, provider_id, name, api_key_or_token) VALUES (1, 1, 'good', 'sk-good')`)
	exec(t, conn, `INSERT INTO provider_keys (id, provider_id, name, api_key_or_token) VALUES (2, 1, 'broken', 'enc:v1:not-ciphertext')`)

	cfg, err := store.LoadHotConfig(ctx, conn)
	if err != nil {
		t.Fatalf("LoadHotConfig with broken rows: %v", err)
	}
	if cfg.Skipped != 3 {
		t.Errorf("skipped = %d, want 3", cfg.Skipped)
	}
	if len(cfg.Providers) != 1 || cfg.Providers[0].Name != "good" {
		t.Errorf("providers = %+v, want only the readable one", cfg.Providers)
	}
	if len(cfg.Models) != 1 || cfg.Models[0].ModelID != "good-model" {
		t.Errorf("models = %+v, want only the readable one", cfg.Models)
	}
	if len(cfg.ProviderKeys) != 1 || cfg.ProviderKeys[0].APIKey.Reveal() != "sk-good" {
		t.Errorf("provider keys = %+v, want only the readable one", cfg.ProviderKeys)
	}
}

func TestLoadSnapshotEmptyDB(t *testing.T) {
	conn := migrate(t)

	snap, err := store.LoadSnapshot(context.Background(), conn)
	if err != nil {
		t.Fatalf("LoadSnapshot: %v", err)
	}

	c := cache.New()
	c.Replace(snap)
	if len(c.ListModels()) != 0 {
		t.Error("empty database produced models")
	}
}

func TestBrokenBalanceProbeKeepsTheProviderInTheSnapshot(t *testing.T) {
	conn := migrate(t)
	ctx := context.Background()
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url, balance_probe_json)
		VALUES (1, 'p', 'custom', 'https://api.example.com', '{not json}')`)
	exec(t, conn, `INSERT INTO models (id, provider_id, model_id, modality, is_enabled) VALUES (1, 1, 'm', 'chat', 1)`)

	cfg, err := store.LoadHotConfig(ctx, conn)
	if err != nil {
		t.Fatalf("LoadHotConfig: %v", err)
	}
	if len(cfg.Providers) != 1 {
		t.Fatalf("providers = %d, want the provider kept despite the probe", len(cfg.Providers))
	}
	if !cfg.Providers[0].BalanceProbe.Empty() {
		t.Errorf("balance probe = %+v, want it cleared", cfg.Providers[0].BalanceProbe)
	}
	if len(cfg.Models) != 1 {
		t.Errorf("models = %d, want the model to stay routable", len(cfg.Models))
	}
}
