package store_test

import (
	"context"
	"database/sql"
	"testing"

	"gorizon-router/internal/store"
)

func TestProviderKeyQuotaWindowBounds(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	const (
		maxSeconds  = int64(9223372036)
		overSeconds = int64(9223372037)
	)
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url) VALUES (1, 'openai', 'openai', 'https://api.openai.com')`)

	if _, err := store.CreateProviderKey(ctx, conn, 1, store.ProviderKeyInput{
		Name: "overflow", APIKey: "sk-secret", QuotaRequests: 1, QuotaWindowSeconds: overSeconds,
	}); err == nil {
		t.Fatal("CreateProviderKey accepted an overflowing quota window")
	}
	keyID, err := store.CreateProviderKey(ctx, conn, 1, store.ProviderKeyInput{
		Name: "max", APIKey: "sk-secret", QuotaRequests: 1, QuotaWindowSeconds: maxSeconds,
	})
	if err != nil {
		t.Fatalf("CreateProviderKey(max) = %v", err)
	}

	if _, err := store.SetProviderKeyQuota(ctx, conn, 1, keyID, 1, 0, overSeconds); err == nil {
		t.Fatal("SetProviderKeyQuota accepted an overflowing quota window")
	}
	if ok, err := store.SetProviderKeyQuota(ctx, conn, 1, keyID, 1, 0, maxSeconds); err != nil || !ok {
		t.Fatalf("SetProviderKeyQuota(max) = %v, %v", ok, err)
	}

	if updated, err := store.UpdateProviderKey(ctx, conn, 1, keyID, store.ProviderKeyInput{
		Name: "max", Weight: 1, QuotaRequests: 1, QuotaWindowSeconds: overSeconds,
	}); err == nil || updated {
		t.Fatal("UpdateProviderKey accepted an overflowing quota window")
	}
}

func TestProviderKeyCRUDQuotaAndPause(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url) VALUES (1, 'openai', 'openai', 'https://api.openai.com')`)
	exec(t, conn, `INSERT INTO proxy_pools (id, name, strategy) VALUES (1, 'main', 'round_robin')`)
	exec(t, conn, `INSERT INTO proxies (id, pool_id, url, protocol) VALUES (1, 1, 'http://127.0.0.1:8080', 'http')`)

	keyID, err := store.CreateProviderKey(ctx, conn, 1, store.ProviderKeyInput{
		Name: "primary", APIKey: "sk-secret", Weight: 2, StickyProxyID: ptrInt64(1),
		QuotaRequests: 45, QuotaWindowSeconds: 5 * 3600,
	})
	if err != nil {
		t.Fatalf("CreateProviderKey: %v", err)
	}
	var name, secret, quota string
	var weight int
	var sticky sql.NullInt64
	if err := conn.QueryRow(`SELECT name, api_key_or_token, weight, sticky_proxy_id, quota_config_json FROM provider_keys WHERE id = ?`, keyID).
		Scan(&name, &secret, &weight, &sticky, &quota); err != nil {
		t.Fatalf("read key: %v", err)
	}
	if name != "primary" || secret != "sk-secret" || weight != 2 || !sticky.Valid || quota == "" {
		t.Errorf("key = %s %s %d %v %s", name, secret, weight, sticky, quota)
	}

	updated, err := store.UpdateProviderKey(ctx, conn, 1, keyID, store.ProviderKeyInput{
		Name: "primary-renamed", Weight: 1,
		QuotaRequests: 100, QuotaTokens: 5000, QuotaWindowSeconds: 3600,
	})
	if err != nil || !updated {
		t.Fatalf("UpdateProviderKey = %v, %v", updated, err)
	}
	if err := conn.QueryRow(`SELECT name, api_key_or_token, weight, sticky_proxy_id, quota_config_json FROM provider_keys WHERE id = ?`, keyID).
		Scan(&name, &secret, &weight, &sticky, &quota); err != nil {
		t.Fatalf("read updated key: %v", err)
	}
	if name != "primary-renamed" || secret != "sk-secret" || weight != 1 || sticky.Valid || quota == "" {
		t.Errorf("updated key = %s %s %d %v %s", name, secret, weight, sticky, quota)
	}

	if active, err := store.SetProviderKeyActive(ctx, conn, 1, keyID, false); err != nil || !active {
		t.Fatalf("pause = %v, %v", active, err)
	}
	var status string
	if err := conn.QueryRow(`SELECT status FROM provider_keys WHERE id = ?`, keyID).Scan(&status); err != nil || status != "disabled" {
		t.Errorf("paused status = %s, %v", status, err)
	}
	if active, err := store.SetProviderKeyActive(ctx, conn, 1, keyID, true); err != nil || !active {
		t.Fatalf("resume = %v, %v", active, err)
	}
	if err := conn.QueryRow(`SELECT status FROM provider_keys WHERE id = ?`, keyID).Scan(&status); err != nil || status != "active" {
		t.Errorf("resumed status = %s, %v", status, err)
	}

	exec(t, conn, `UPDATE provider_keys SET status = 'exhausted', cooldown_until = 12345 WHERE id = ?`, keyID)
	replaced, err := store.UpdateProviderKey(ctx, conn, 1, keyID, store.ProviderKeyInput{
		Name: "primary-renamed", APIKey: "sk-new-secret", Weight: 1,
	})
	if err != nil || !replaced {
		t.Fatalf("replace secret = %v, %v", replaced, err)
	}
	var cooldown sql.NullInt64
	if err := conn.QueryRow(`SELECT api_key_or_token, status, cooldown_until FROM provider_keys WHERE id = ?`, keyID).
		Scan(&secret, &status, &cooldown); err != nil {
		t.Fatalf("read replaced key: %v", err)
	}
	if secret != "sk-new-secret" || status != "active" || cooldown.Valid {
		t.Errorf("replaced key = %s %s %v, want an active key without a cooldown", secret, status, cooldown)
	}

	if cleared, err := store.SetProviderKeyQuota(ctx, conn, 1, keyID, 0, 0, 0); err != nil || !cleared {
		t.Fatalf("clear quota = %v, %v", cleared, err)
	}
	var nullQuota sql.NullString
	if err := conn.QueryRow(`SELECT quota_config_json FROM provider_keys WHERE id = ?`, keyID).Scan(&nullQuota); err != nil || nullQuota.Valid {
		t.Errorf("cleared quota = %v, %v", nullQuota, err)
	}

	if deleted, err := store.DeleteProviderKey(ctx, conn, 2, keyID); err != nil || deleted {
		t.Errorf("foreign delete = %v, %v", deleted, err)
	}
	if deleted, err := store.DeleteProviderKey(ctx, conn, 1, keyID); err != nil || !deleted {
		t.Errorf("delete = %v, %v", deleted, err)
	}
}
