package store

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"gorizon-router/internal/db"
)

// A new column must be either exported or listed here as runtime state, so a
// migration cannot silently drop configuration from exports.
func TestExportCoversEveryConfigurationColumn(t *testing.T) {
	runtime := map[string][]string{
		"proxies":       {"is_alive", "latency_ms", "last_checked_at"},
		"provider_keys": {"cooldown_until", "quota_state_json", "last_used_at"},
		"client_keys":   {"limit_state_json"},
		"models":         {"upstream_io_json", "upstream_missing"},
	}
	conn, err := db.Open(filepath.Join(t.TempDir(), "columns.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, table := range transferTables {
		rows, err := conn.Query(`SELECT name FROM pragma_table_info(?)`, table.name)
		if err != nil {
			t.Fatalf("columns: %v", err)
		}
		for rows.Next() {
			var column string
			if err := rows.Scan(&column); err != nil {
				t.Fatalf("scan: %v", err)
			}
			if !slices.Contains(table.columns, column) && !slices.Contains(runtime[table.name], column) {
				t.Errorf("%s.%s is neither exported nor marked as runtime state", table.name, column)
			}
		}
		rows.Close()
	}
}
