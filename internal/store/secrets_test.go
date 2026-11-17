package store_test

import (
	"context"
	"strings"
	"testing"

	"gorizon-router/internal/secretbox"
	"gorizon-router/internal/store"
)

const secretTestKey = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func secretTestBox(t *testing.T) *secretbox.Box {
	t.Helper()
	box, err := secretbox.New(secretTestKey)
	if err != nil {
		t.Fatalf("secretbox.New: %v", err)
	}
	return box
}

func TestProviderSecretsAreEncryptedAtRest(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	box := secretTestBox(t)
	store.SetSecretBox(box)
	t.Cleanup(func() { store.SetSecretBox(nil) })

	providerID, err := store.CreateProvider(ctx, conn, store.ProviderInput{
		Name: "openrouter", Type: "openrouter", BaseURL: "https://openrouter.ai/api/v1",
		KeyRotation: "round_robin", AuthScheme: "bearer", Enabled: true,
	})
	if err != nil {
		t.Fatalf("CreateProvider: %v", err)
	}
	keyID, err := store.CreateProviderKey(ctx, conn, providerID, store.ProviderKeyInput{
		Name: "main", APIKey: "sk-or-secret-value", Weight: 1,
	})
	if err != nil {
		t.Fatalf("CreateProviderKey: %v", err)
	}

	var storedKey, storedHeaders string
	if err := conn.QueryRow(`SELECT api_key_or_token FROM provider_keys WHERE id = ?`, keyID).Scan(&storedKey); err != nil {
		t.Fatalf("read key: %v", err)
	}
	if !secretbox.IsSealed(storedKey) || strings.Contains(storedKey, "sk-or-secret-value") {
		t.Errorf("stored key = %q, want ciphertext", storedKey)
	}
	if err := conn.QueryRow(`SELECT custom_headers_json FROM providers WHERE id = ?`, providerID).Scan(&storedHeaders); err != nil {
		t.Fatalf("read headers: %v", err)
	}
	if !secretbox.IsSealed(storedHeaders) || strings.Contains(storedHeaders, "bearer") {
		t.Errorf("stored headers = %q, want ciphertext", storedHeaders)
	}

	cfg, err := store.LoadHotConfig(ctx, conn)
	if err != nil {
		t.Fatalf("LoadHotConfig: %v", err)
	}
	if len(cfg.ProviderKeys) != 1 || cfg.ProviderKeys[0].APIKey.Reveal() != "sk-or-secret-value" {
		t.Errorf("loaded key = %+v", cfg.ProviderKeys)
	}
	if len(cfg.Providers) != 1 || cfg.Providers[0].AuthScheme != "bearer" {
		t.Errorf("loaded provider = %+v", cfg.Providers)
	}
}

func TestProxyURLIsEncryptedAtRest(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	box := secretTestBox(t)
	store.SetSecretBox(box)
	t.Cleanup(func() { store.SetSecretBox(nil) })

	poolID, err := store.CreateProxyPool(ctx, conn, store.ProxyPoolInput{
		Name: "pool", Strategy: "round_robin", CheckIntervalSec: 30,
	})
	if err != nil {
		t.Fatalf("CreateProxyPool: %v", err)
	}
	proxyID, err := store.AddProxy(ctx, conn, poolID, "http://user:pass@10.0.0.1:8080")
	if err != nil {
		t.Fatalf("AddProxy: %v", err)
	}
	var stored string
	if err := conn.QueryRow(`SELECT url FROM proxies WHERE id = ?`, proxyID).Scan(&stored); err != nil {
		t.Fatalf("read proxy: %v", err)
	}
	if !secretbox.IsSealed(stored) || strings.Contains(stored, "pass") {
		t.Errorf("stored proxy = %q, want ciphertext", stored)
	}
	configs, err := store.LoadProxyState(ctx, conn)
	if err != nil {
		t.Fatalf("LoadProxyState: %v", err)
	}
	if len(configs) != 1 || configs[0].URL != "http://user:pass@10.0.0.1:8080" {
		t.Errorf("configs = %+v", configs)
	}
}

func TestMasterKeyCanaryRejectsAnotherKey(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	box := secretTestBox(t)

	if err := store.EnsureMasterKeyCanary(ctx, conn, box); err != nil {
		t.Fatalf("create canary: %v", err)
	}
	if err := store.EnsureMasterKeyCanary(ctx, conn, box); err != nil {
		t.Fatalf("verify canary: %v", err)
	}
	other, err := secretbox.New(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatalf("secretbox.New: %v", err)
	}
	if err := store.EnsureMasterKeyCanary(ctx, conn, other); err == nil {
		t.Fatal("a different key passed the canary check")
	}
}

func TestEncryptLegacySecretsRewritesPlaintextRows(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	box := secretTestBox(t)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := conn.ExecContext(ctx, query, args...); err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
	}
	exec(`INSERT INTO proxy_pools (id, name, strategy, check_interval_sec) VALUES (1, 'p', 'round_robin', 30)`)
	exec(`INSERT INTO providers (id, name, type, base_url, custom_headers_json) VALUES (1, 'a', 'openai', 'https://a', '{"auth_scheme":"bearer"}')`)
	exec(`INSERT INTO provider_keys (id, provider_id, name, api_key_or_token) VALUES (1, 1, 'k', 'sk-plain')`)
	exec(`INSERT INTO proxies (id, pool_id, url, protocol) VALUES (1, 1, 'http://10.0.0.1:8080', 'http')`)

	migrated, err := store.EncryptLegacySecrets(ctx, conn, box)
	if err != nil {
		t.Fatalf("EncryptLegacySecrets: %v", err)
	}
	if migrated != 3 {
		t.Errorf("migrated = %d, want 3", migrated)
	}
	for _, target := range []struct{ table, column string }{
		{"provider_keys", "api_key_or_token"},
		{"proxies", "url"},
		{"providers", "custom_headers_json"},
	} {
		var stored string
		query := "SELECT " + target.column + " FROM " + target.table + " WHERE id = 1"
		if err := conn.QueryRow(query).Scan(&stored); err != nil {
			t.Fatalf("read %s: %v", target.table, err)
		}
		if !secretbox.IsSealed(stored) {
			t.Errorf("%s.%s = %q, still plaintext", target.table, target.column, stored)
		}
	}
	again, err := store.EncryptLegacySecrets(ctx, conn, box)
	if err != nil {
		t.Fatalf("second EncryptLegacySecrets: %v", err)
	}
	if again != 0 {
		t.Errorf("second run migrated %d rows, want 0", again)
	}
}
