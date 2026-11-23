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
		AllowedIPs:    []string{"10.0.0.0/8"},
		RPMLimit:      60, RPDLimit: 1000, TPMLimit: 100000, BudgetLimit: 25,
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

	updated, err := store.UpdateClientKey(ctx, conn, id, store.ClientKeyUpdate{
		Name: "app-renamed", RPMLimit: ptr(int64(120)), ResetPeriod: ptr(domain.ResetNever),
		CacheEnabled: ptr(false), Active: ptr(false),
	})
	if err != nil || !updated {
		t.Fatalf("UpdateClientKey = %v, %v", updated, err)
	}
	var rpd int64
	var allowedIPs sql.NullString
	if err := conn.QueryRow(`
		SELECT name, key_hash, allowed_models_json, rpm_limit, rpd_limit, allowed_ips_json, reset_period, cache_enabled, is_active
		FROM client_keys WHERE id = ?
	`, id).Scan(&name, &hash, &allowed, new(int64), &rpd, &allowedIPs, &reset, &cache, &active); err != nil {
		t.Fatalf("read updated client key: %v", err)
	}
	if rpd != 1000 || !allowedIPs.Valid || allowedIPs.String != `["10.0.0.0/8"]` {
		t.Errorf("partial update wiped limits: rpd=%d ips=%v", rpd, allowedIPs)
	}
	if name != "app-renamed" || hash != "hash-1" || !allowed.Valid || allowed.String != `["gpt-4o","smart-chat"]` || reset != "never" || cache != 0 || active != 0 {
		t.Errorf("updated key = %s %s %v %s %d %d", name, hash, allowed, reset, cache, active)
	}

	partial, err := store.UpdateClientKey(ctx, conn, id, store.ClientKeyUpdate{Name: "app"})
	if err != nil || !partial {
		t.Fatalf("partial UpdateClientKey = %v, %v", partial, err)
	}
	if err := conn.QueryRow(`
		SELECT name, key_hash, allowed_models_json, rpm_limit, rpd_limit, allowed_ips_json, reset_period, cache_enabled, is_active
		FROM client_keys WHERE id = ?
	`, id).Scan(&name, &hash, &allowed, new(int64), &rpd, &allowedIPs, &reset, &cache, &active); err != nil {
		t.Fatalf("read partially updated client key: %v", err)
	}
	if name != "app" || rpd != 1000 || !allowedIPs.Valid || allowedIPs.String != `["10.0.0.0/8"]` ||
		!allowed.Valid || allowed.String != `["gpt-4o","smart-chat"]` || reset != "never" || cache != 0 || active != 0 {
		t.Errorf("partial update changed fields: name=%s allowed=%v rpd=%d ips=%v reset=%s cache=%d active=%d",
			name, allowed, rpd, allowedIPs, reset, cache, active)
	}

	if deleted, err := store.DeleteClientKey(ctx, conn, id); err != nil || !deleted {
		t.Errorf("DeleteClientKey = %v, %v", deleted, err)
	}
}

func ptr[T any](value T) *T { return &value }

func TestReissueClientKeyRotatesSecretAndReactivates(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	id, err := store.CreateClientKey(ctx, conn, store.ClientKeyInput{
		Name: "app", KeyHash: "hash-old", KeyPrefix: "sk-grzn-old",
		ResetPeriod: domain.ResetNever, Active: false,
	})
	if err != nil {
		t.Fatalf("CreateClientKey: %v", err)
	}
	updated, err := store.ReissueClientKey(ctx, conn, id, "hash-new", "sk-grzn-new")
	if err != nil || !updated {
		t.Fatalf("ReissueClientKey = %v, %v", updated, err)
	}
	var hash, prefix, name string
	var active int
	if err := conn.QueryRow(`SELECT name, key_hash, key_prefix, is_active FROM client_keys WHERE id = ?`, id).
		Scan(&name, &hash, &prefix, &active); err != nil {
		t.Fatalf("read reissued key: %v", err)
	}
	if name != "app" || hash != "hash-new" || prefix != "sk-grzn-new" || active != 1 {
		t.Errorf("reissued key = %s %s %s %d", name, hash, prefix, active)
	}
	if updated, err := store.ReissueClientKey(ctx, conn, 999, "hash-x", "sk-grzn-x"); err != nil || updated {
		t.Errorf("missing key reissue = %v, %v", updated, err)
	}
}
