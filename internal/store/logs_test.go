package store_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"gorizon-router/internal/db"
	"gorizon-router/internal/store"
)

func logDB(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "logs.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return conn
}

func seedLog(t *testing.T, conn *sql.DB, createdAt int64, keyID int64, model string, status int, cacheHit int) {
	t.Helper()
	if _, err := conn.Exec(`
		INSERT INTO request_logs (created_at, client_key_id, client_key_name, model_requested,
			model_used, modality, status_code, is_cache_hit, duration_ms)
		VALUES (?, ?, 'app', ?, ?, 'chat', ?, ?, 10)
	`, createdAt, keyID, model, model, status, cacheHit); err != nil {
		t.Fatalf("seed log: %v", err)
	}
}

func TestQueryLogsClampsLargeLimitsTo500(t *testing.T) {
	conn := logDB(t)
	if _, err := conn.Exec(`
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 600)
		INSERT INTO request_logs (created_at, model_requested, model_used, modality, status_code, duration_ms)
		SELECT 1700000000 + i, 'm', 'm', 'chat', 200, 1 FROM n
	`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	rows, err := store.QueryLogs(context.Background(), conn, store.LogFilter{Limit: 5000})
	if err != nil {
		t.Fatalf("QueryLogs: %v", err)
	}
	if len(rows) != 500 {
		t.Errorf("rows = %d, want 500", len(rows))
	}
	rows, err = store.QueryLogs(context.Background(), conn, store.LogFilter{})
	if err != nil {
		t.Fatalf("QueryLogs default: %v", err)
	}
	if len(rows) != 100 {
		t.Errorf("default rows = %d, want 100", len(rows))
	}
}

func TestQueryLogsFiltersByProviderKey(t *testing.T) {
	conn := logDB(t)
	if _, err := conn.Exec(`INSERT INTO providers (id, name, type, base_url) VALUES (7, 'openai', 'openai', 'https://x')`); err != nil {
		t.Fatalf("seed provider: %v", err)
	}
	if _, err := conn.Exec(`
		INSERT INTO request_logs (created_at, provider_id, provider_key_id, model_requested, model_used,
			modality, status_code, duration_ms)
		VALUES (100, 7, 42, 'a', 'a', 'chat', 200, 5)
	`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := conn.Exec(`
		INSERT INTO request_logs (created_at, provider_key_id, model_requested, model_used,
			modality, status_code, duration_ms)
		VALUES (101, 43, 'b', 'b', 'chat', 200, 5)
	`); err != nil {
		t.Fatalf("seed: %v", err)
	}

	rows, err := store.QueryLogs(context.Background(), conn, store.LogFilter{ProviderKeyID: 42})
	if err != nil {
		t.Fatalf("QueryLogs: %v", err)
	}
	if len(rows) != 1 || rows[0].ProviderKeyID != 42 || rows[0].ProviderName != "openai" {
		t.Errorf("rows = %+v, want provider key 42 with its provider name", rows)
	}
}

func TestQueryLogsFiltersByRequestID(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	if _, err := conn.Exec(`
		INSERT INTO request_logs (request_id, created_at, model_requested, model_used, modality, status_code, duration_ms)
		VALUES ('trace-1', 100, 'a', 'a', 'chat', 200, 5),
		       ('trace-2', 101, 'b', 'b', 'chat', 200, 5)
	`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	rows, err := store.QueryLogs(ctx, conn, store.LogFilter{RequestID: "trace-1"})
	if err != nil {
		t.Fatalf("QueryLogs: %v", err)
	}
	if len(rows) != 1 || rows[0].RequestID != "trace-1" {
		t.Errorf("rows = %+v, want only trace-1", rows)
	}
}

func TestQueryLogsNewestFirstWithFilters(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()

	seedLog(t, conn, 100, 1, "a", 200, 0)
	seedLog(t, conn, 200, 1, "b", 429, 0)
	seedLog(t, conn, 300, 2, "a", 200, 1)

	all, err := store.QueryLogs(ctx, conn, store.LogFilter{})
	if err != nil {
		t.Fatalf("QueryLogs: %v", err)
	}
	if len(all) != 3 || all[0].CreatedAt.Unix() != 300 || all[2].CreatedAt.Unix() != 100 {
		t.Errorf("order = %+v, want newest first", all)
	}
	if all[0].ID == 0 || all[1].ID == 0 || all[2].ID == 0 {
		t.Errorf("ids = %+v, want stored request ids", all)
	}

	byKey, _ := store.QueryLogs(ctx, conn, store.LogFilter{ClientKeyID: 1})
	if len(byKey) != 2 {
		t.Errorf("key filter = %d rows, want 2", len(byKey))
	}
	byStatus, _ := store.QueryLogs(ctx, conn, store.LogFilter{Status: 429})
	if len(byStatus) != 1 || byStatus[0].ModelRequested != "b" {
		t.Errorf("status filter = %+v", byStatus)
	}
	byCache, _ := store.QueryLogs(ctx, conn, store.LogFilter{CacheOnly: true})
	if len(byCache) != 1 || !byCache[0].CacheHit {
		t.Errorf("cache filter = %+v", byCache)
	}
	limited, _ := store.QueryLogs(ctx, conn, store.LogFilter{Limit: 1})
	if len(limited) != 1 {
		t.Errorf("limit = %d rows, want 1", len(limited))
	}
}
