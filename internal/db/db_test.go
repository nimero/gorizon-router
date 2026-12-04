package db_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gorizon-router/internal/db"
)

func testConn(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	ctx := context.Background()
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return conn
}

func TestOpenSetsPragmas(t *testing.T) {
	conn := testConn(t)

	ctx := context.Background()
	var mode string
	if err := conn.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatalf("query journal_mode: %v", err)
	}
	if mode != "wal" {
		t.Errorf("journal_mode = %q, want wal", mode)
	}

	var busy int
	if err := conn.QueryRowContext(ctx, `PRAGMA busy_timeout`).Scan(&busy); err != nil {
		t.Fatalf("query busy_timeout: %v", err)
	}
	if busy != 5000 {
		t.Errorf("busy_timeout = %d, want 5000", busy)
	}

	var synchronous int
	if err := conn.QueryRowContext(ctx, `PRAGMA synchronous`).Scan(&synchronous); err != nil {
		t.Fatalf("query synchronous: %v", err)
	}
	if synchronous != 1 { // 1 == NORMAL
		t.Errorf("synchronous = %d, want 1 (NORMAL)", synchronous)
	}

	var foreignKeys int
	if err := conn.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
		t.Fatalf("query foreign_keys: %v", err)
	}
	if foreignKeys != 1 {
		t.Errorf("foreign_keys = %d, want 1", foreignKeys)
	}
}

// The spec tables, daily_stats and the migration ledger, and nothing else.
func TestMigrateCreatesAllTables(t *testing.T) {
	conn := testConn(t)

	ctx := context.Background()
	rows, err := conn.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		t.Fatalf("query tables: %v", err)
	}
	defer rows.Close()

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan table name: %v", err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate tables: %v", err)
	}

	want := []string{
		"client_keys", "combos", "daily_model_stats", "daily_stats", "models", "provider_keys",
		"providers", "proxies", "proxy_pools", "request_logs",
		"response_cache", "response_cache_stats", "schema_migrations", "settings", "video_tasks",
	}
	slices.Sort(names)
	if !slices.Equal(names, want) {
		t.Errorf("tables = %v, want %v", names, want)
	}
}

func TestMigrateIsIdempotent(t *testing.T) {
	conn := testConn(t)

	ctx := context.Background()
	var before int
	if err := conn.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM schema_migrations`).Scan(&before); err != nil {
		t.Fatalf("count migrations: %v", err)
	}
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("third migrate: %v", err)
	}

	var applied int
	if err := conn.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM schema_migrations`).Scan(&applied); err != nil {
		t.Fatalf("count migrations: %v", err)
	}
	if applied != before {
		t.Errorf("applied migrations = %d, want %d after re-running", applied, before)
	}
}

// The database rejects illegal values even when application code has a bug.
func TestChecksRejectIllegalValues(t *testing.T) {
	conn := testConn(t)
	ctx := context.Background()

	if _, err := conn.ExecContext(ctx, `
		INSERT INTO providers (name, type, base_url) VALUES ('p', 'openai', 'https://api.openai.com')
	`); err != nil {
		t.Fatalf("seed provider: %v", err)
	}
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO proxy_pools (name, strategy) VALUES ('pool', 'round_robin')`); err != nil {
		t.Fatalf("seed pool: %v", err)
	}

	tests := []struct {
		name  string
		query string
	}{
		{
			name:  "model with unknown modality",
			query: `INSERT INTO models (provider_id, model_id, modality) VALUES (1, 'm', 'brainwave')`,
		},
		{
			name:  "provider key with unknown status",
			query: `INSERT INTO provider_keys (provider_id, name, api_key_or_token, status) VALUES (1, 'k', 'sk', 'floating')`,
		},
		{
			name:  "client key with unknown reset period",
			query: `INSERT INTO client_keys (name, key_hash, key_prefix, reset_period) VALUES ('c', 'h', 'pre', 'hourly')`,
		},
		{
			name:  "proxy with unknown protocol",
			query: `INSERT INTO proxies (pool_id, url, protocol) VALUES (1, 'http://x', 'quic')`,
		},
		{
			name:  "provider key with zero weight",
			query: `INSERT INTO provider_keys (provider_id, name, api_key_or_token, weight) VALUES (1, 'k', 'sk', 0)`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := conn.ExecContext(ctx, tt.query); err == nil {
				t.Fatal("insert succeeded, want rejection")
			}
		})
	}
}

// Deleting a provider cascades to its keys; orphan keys are rejected.
func TestForeignKeysEnforced(t *testing.T) {
	conn := testConn(t)
	ctx := context.Background()

	if _, err := conn.ExecContext(ctx, `
		INSERT INTO providers (name, type, base_url) VALUES ('p', 'openai', 'https://api.openai.com')
	`); err != nil {
		t.Fatalf("seed provider: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO provider_keys (provider_id, name, api_key_or_token) VALUES (999, 'k', 'sk')
	`); err == nil {
		t.Fatal("insert key for nonexistent provider succeeded, want rejection")
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO provider_keys (provider_id, name, api_key_or_token) VALUES (1, 'k', 'sk')
	`); err != nil {
		t.Fatalf("insert key for real provider: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `DELETE FROM providers WHERE id = 1`); err != nil {
		t.Fatalf("delete provider: %v", err)
	}

	var count int
	if err := conn.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM provider_keys`).Scan(&count); err != nil {
		t.Fatalf("count keys: %v", err)
	}
	if count != 0 {
		t.Errorf("provider_keys rows = %d, want 0 after provider delete", count)
	}
}

func TestOpenRelativePathStaysInTheWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	conn, err := db.Open(filepath.Join("data", "gorizon.db"))
	if err != nil {
		t.Fatalf("Open relative: %v", err)
	}
	conn.Close()
	if _, err := os.Stat(filepath.Join(dir, "data", "gorizon.db")); err != nil {
		t.Fatalf("database was not created in the working directory: %v", err)
	}
}

func TestOpenWriteUsesOneConnection(t *testing.T) {
	conn, err := db.OpenWrite(filepath.Join(t.TempDir(), "write.db"))
	if err != nil {
		t.Fatalf("OpenWrite: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if got := conn.Stats().MaxOpenConnections; got != 1 {
		t.Errorf("MaxOpenConnections = %d, want 1", got)
	}
}

func TestOpenWriteCommitsTransactions(t *testing.T) {
	conn, err := db.OpenWrite(filepath.Join(t.TempDir(), "write.db"))
	if err != nil {
		t.Fatalf("OpenWrite: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	tx, err := conn.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err := tx.Exec(`INSERT INTO settings (key, value) VALUES ('write_probe', '1')`); err != nil {
		tx.Rollback()
		t.Fatalf("insert: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	var value string
	if err := conn.QueryRow(`SELECT value FROM settings WHERE key = 'write_probe'`).Scan(&value); err != nil || value != "1" {
		t.Fatalf("read back = %q, %v", value, err)
	}
}

func TestOpenRejectsEmptyPath(t *testing.T) {
	if _, err := db.Open(""); err == nil {
		t.Fatal("open with empty path succeeded, want error")
	} else if !strings.Contains(err.Error(), "empty database path") {
		t.Errorf("error = %v, want it to name the empty path", err)
	}
}
