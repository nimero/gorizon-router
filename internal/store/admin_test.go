package store_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"gorizon-router/internal/store"
)

func TestListProvidersGroupsKeysAndModels(t *testing.T) {
	conn := logDB(t)
	exec(t, conn, `INSERT INTO proxy_pools (id, name, strategy) VALUES (1, 'main', 'round_robin')`)
	exec(t, conn, `INSERT INTO proxies (id, pool_id, url, protocol, is_alive) VALUES (1, 1, 'http://10.0.0.1:8080', 'http', 1)`)
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url, proxy_pool_id, kill_switch, key_rotation_strategy, is_enabled)
		VALUES (1, 'openai', 'openai', 'https://api.openai.com', 1, 1, 'failover', 1)`)
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url, is_enabled)
		VALUES (2, 'retired', 'custom', 'https://retired.example', 0)`)
	exec(t, conn, `INSERT INTO provider_keys (id, provider_id, name, api_key_or_token, weight, status, last_used_at)
		VALUES (10, 1, 'primary', 'sk-very-secret-key-1234', 3, 'active', ?)`, time.Now().Unix())
	exec(t, conn, `INSERT INTO provider_keys (id, provider_id, name, api_key_or_token, weight, status)
		VALUES (11, 1, 'backup', 'sk-second-secret-5678', 1, 'cooldown')`)
	exec(t, conn, `INSERT INTO models (id, provider_id, model_id, modality) VALUES (100, 1, 'gpt-4o', 'chat')`)
	exec(t, conn, `INSERT INTO models (id, provider_id, model_id, modality) VALUES (101, 1, 'gpt-4o-mini', 'chat')`)

	providers, err := store.ListProviders(context.Background(), conn)
	if err != nil {
		t.Fatalf("ListProviders: %v", err)
	}
	if len(providers) != 2 {
		t.Fatalf("providers = %d, want 2 (disabled rows are visible to the admin)", len(providers))
	}

	var openai store.ProviderAdmin
	for _, p := range providers {
		if p.ID == 1 {
			openai = p
		}
	}
	if openai.Name != "openai" || openai.ProxyPoolID == nil || *openai.ProxyPoolID != 1 || !openai.KillSwitch {
		t.Errorf("provider = %+v", openai)
	}
	if openai.ModelCount != 2 || len(openai.Models) != 2 {
		t.Errorf("models = %d/%d, want 2", openai.ModelCount, len(openai.Models))
	}
	if len(openai.Keys) != 2 {
		t.Fatalf("keys = %d, want 2", len(openai.Keys))
	}
	for _, k := range openai.Keys {
		if k.KeyHint == "sk-very-secret-key-1234" || k.KeyHint == "sk-second-secret-5678" {
			t.Errorf("key hint leaked the raw credential: %q", k.KeyHint)
		}
	}
	if openai.Keys[0].Weight != 3 || openai.Keys[1].Status != "cooldown" {
		t.Errorf("keys = %+v", openai.Keys)
	}
}

func TestShortProviderKeyHintIsRedacted(t *testing.T) {
	conn := logDB(t)
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url) VALUES (1, 'openai', 'openai', 'https://api.openai.com')`)
	exec(t, conn, `INSERT INTO provider_keys (id, provider_id, name, api_key_or_token)
		VALUES (10, 1, 'short', 'sk-short-secret')`)

	providers, err := store.ListProviders(context.Background(), conn)
	if err != nil {
		t.Fatalf("ListProviders: %v", err)
	}
	if len(providers) != 1 || len(providers[0].Keys) != 1 {
		t.Fatalf("providers = %+v", providers)
	}
	if got := providers[0].Keys[0].KeyHint; got != "[set]" {
		t.Errorf("short key hint = %q, want [set]", got)
	}
}

func TestListClientKeysIncludesInactiveAndLimits(t *testing.T) {
	conn := logDB(t)
	exec(t, conn, `INSERT INTO client_keys (id, name, key_hash, key_prefix, allowed_models_json,
		rpm_limit, tpm_limit, budget_limit, budget_used, reset_period, cache_enabled, is_active)
		VALUES (1, 'app', 'hash-1', 'sk-grzn-ab', '["gpt-4o"]', 60, 100000, 25, 7.5, 'monthly', 1, 1)`)
	exec(t, conn, `INSERT INTO client_keys (id, name, key_hash, key_prefix, is_active)
		VALUES (2, 'old', 'hash-2', 'sk-grzn-cd', 0)`)

	keys, err := store.ListClientKeys(context.Background(), conn)
	if err != nil {
		t.Fatalf("ListClientKeys: %v", err)
	}
	if len(keys) != 2 {
		t.Fatalf("keys = %d, want 2", len(keys))
	}
	if keys[0].KeyPrefix != "sk-grzn-ab" || keys[0].RPMLimit != 60 || keys[0].BudgetLimit != 25 || !keys[0].CacheEnabled {
		t.Errorf("active key = %+v", keys[0])
	}
	if len(keys[0].AllowedModels) != 1 || keys[0].AllowedModels[0] != "gpt-4o" {
		t.Errorf("allowed models = %v", keys[0].AllowedModels)
	}
	if keys[1].Active {
		t.Errorf("inactive key reported active: %+v", keys[1])
	}
}

func TestListProxyPoolsJoinsLiveDBState(t *testing.T) {
	conn := logDB(t)
	exec(t, conn, `INSERT INTO proxy_pools (id, name, strategy, health_check_url, check_interval_sec)
		VALUES (1, 'main', 'sticky', 'https://example.com', 30)`)
	exec(t, conn, `INSERT INTO proxies (id, pool_id, url, protocol, is_alive, latency_ms, last_checked_at)
		VALUES (1, 1, 'http://user:pass@10.0.0.1:8080', 'http', 1, 42, ?)`, time.Now().Unix())
	exec(t, conn, `INSERT INTO proxies (id, pool_id, url, protocol, is_alive)
		VALUES (2, 1, 'socks5://10.0.0.2:1080', 'socks5', 0)`)

	pools, err := store.ListProxyPools(context.Background(), conn)
	if err != nil {
		t.Fatalf("ListProxyPools: %v", err)
	}
	if len(pools) != 1 || pools[0].Strategy != "sticky" || pools[0].CheckIntervalSec != 30 {
		t.Fatalf("pools = %+v", pools)
	}
	if len(pools[0].Proxies) != 2 {
		t.Fatalf("proxies = %d, want 2", len(pools[0].Proxies))
	}
	if pools[0].Proxies[0].LatencyMs != 42 || !pools[0].Proxies[0].Alive {
		t.Errorf("proxy = %+v", pools[0].Proxies[0])
	}
}

func TestResetProviderKeyScopesByProvider(t *testing.T) {
	conn := logDB(t)
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url) VALUES (1, 'openai', 'openai', 'https://a')`)
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url) VALUES (2, 'other', 'custom', 'https://b')`)
	exec(t, conn, `INSERT INTO provider_keys (id, provider_id, name, api_key_or_token, status, cooldown_until)
		VALUES (10, 1, 'primary', 'sk-x', 'exhausted', 123)`)

	updated, err := store.ResetProviderKey(context.Background(), conn, 1, 10)
	if err != nil || !updated {
		t.Fatalf("reset = %v, %v", updated, err)
	}
	var status string
	var cooldown sql.NullInt64
	if err := conn.QueryRow(`SELECT status, cooldown_until FROM provider_keys WHERE id = 10`).Scan(&status, &cooldown); err != nil {
		t.Fatalf("read: %v", err)
	}
	if status != "active" || cooldown.Valid {
		t.Errorf("key = %s / %v, want active and no cooldown", status, cooldown)
	}

	foreign, err := store.ResetProviderKey(context.Background(), conn, 2, 10)
	if err != nil || foreign {
		t.Errorf("foreign reset = %v, %v, want false", foreign, err)
	}
}

func TestSettingsRoundTripAndUpsert(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()

	missing, err := store.GetSetting(ctx, conn, "ui_language")
	if err != nil || missing != "" {
		t.Fatalf("missing setting = %q, %v", missing, err)
	}
	if err := store.SetSetting(ctx, conn, "ui_language", "en"); err != nil {
		t.Fatalf("set en: %v", err)
	}
	if err := store.SetSetting(ctx, conn, "ui_language", "ru"); err != nil {
		t.Fatalf("set ru: %v", err)
	}
	value, err := store.GetSetting(ctx, conn, "ui_language")
	if err != nil || value != "ru" {
		t.Errorf("setting = %q, %v, want ru", value, err)
	}
}

func TestSetAdminPasswordAndEpochIsAtomic(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	if err := store.SetSetting(ctx, conn, "admin_password_hash", "old-hash"); err != nil {
		t.Fatalf("seed hash: %v", err)
	}
	if err := store.SetSetting(ctx, conn, "admin_session_epoch", "1"); err != nil {
		t.Fatalf("seed epoch: %v", err)
	}
	exec(t, conn, `
		CREATE TRIGGER fail_admin_hash BEFORE UPDATE ON settings
		WHEN OLD.key = 'admin_password_hash'
		BEGIN SELECT RAISE(ABORT, 'hash write failed'); END
	`)

	if err := store.SetAdminPasswordAndEpoch(ctx, conn, "new-hash", "2"); err == nil {
		t.Fatal("SetAdminPasswordAndEpoch succeeded while the hash write was rejected")
	}
	hash, _ := store.GetSetting(ctx, conn, "admin_password_hash")
	epoch, _ := store.GetSetting(ctx, conn, "admin_session_epoch")
	if hash != "old-hash" || epoch != "1" {
		t.Errorf("after a failed write hash=%q epoch=%q, want the old pair", hash, epoch)
	}

	exec(t, conn, `DROP TRIGGER fail_admin_hash`)
	if err := store.SetAdminPasswordAndEpoch(ctx, conn, "new-hash", "2"); err != nil {
		t.Fatalf("SetAdminPasswordAndEpoch: %v", err)
	}
	hash, _ = store.GetSetting(ctx, conn, "admin_password_hash")
	epoch, _ = store.GetSetting(ctx, conn, "admin_session_epoch")
	if hash != "new-hash" || epoch != "2" {
		t.Errorf("after a successful write hash=%q epoch=%q, want the new pair", hash, epoch)
	}
}

func TestListSettingsSkipsReservedKeysAndKeepsKeyOrder(t *testing.T) {
	conn := logDB(t)
	exec(t, conn, `INSERT INTO settings (key, value) VALUES ('currency', '{"base":"USD"}')`)
	exec(t, conn, `INSERT INTO settings (key, value) VALUES ('admin_password_hash', '$2a$hash')`)
	exec(t, conn, `INSERT INTO settings (key, value) VALUES ('admin_jwt_secret', 'secret')`)

	settings, err := store.ListSettings(context.Background(), conn)
	if err != nil {
		t.Fatalf("ListSettings: %v", err)
	}
	if len(settings) != 1 || settings[0].Key != "currency" {
		t.Errorf("settings = %+v, want only the editable currency row", settings)
	}
}

func TestListProvidersCountsPriceSources(t *testing.T) {
	conn := logDB(t)
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url) VALUES (1, 'openai', 'openai', 'https://api.openai.com')`)
	exec(t, conn, `INSERT INTO models (provider_id, model_id, modality, price_source) VALUES (1, 'a', 'chat', 'sync')`)
	exec(t, conn, `INSERT INTO models (provider_id, model_id, modality, price_source) VALUES (1, 'b', 'chat', 'sync')`)
	exec(t, conn, `INSERT INTO models (provider_id, model_id, modality, price_source) VALUES (1, 'c', 'chat', 'manual')`)

	providers, err := store.ListProviders(context.Background(), conn)
	if err != nil {
		t.Fatalf("ListProviders: %v", err)
	}
	if len(providers) != 1 {
		t.Fatalf("providers = %d, want 1", len(providers))
	}
	p := providers[0]
	if p.ModelCount != 3 || p.SyncModelCount != 2 || p.ManualModelCount != 1 {
		t.Errorf("counts = total %d sync %d manual %d, want 3/2/1", p.ModelCount, p.SyncModelCount, p.ManualModelCount)
	}
}
