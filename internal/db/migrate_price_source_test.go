package db

import (
	"context"
	"path/filepath"
	"testing"

	"gorizon-router/internal/store"
)

func TestPriceSourceMigrationMarksExistingModelsManual(t *testing.T) {
	conn, err := open(filepath.Join(t.TempDir(), "migration.db"), "")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	ctx := context.Background()

	if _, err := conn.ExecContext(ctx, `
		CREATE TABLE schema_migrations (
			version    INTEGER PRIMARY KEY,
			name       TEXT    NOT NULL,
			applied_at INTEGER NOT NULL
		) STRICT
	`); err != nil {
		t.Fatalf("create migration ledger: %v", err)
	}
	for _, migration := range migrations {
		if migration.version > 15 {
			continue
		}
		if err := applyMigration(ctx, conn, migration); err != nil {
			t.Fatalf("apply migration %d: %v", migration.version, err)
		}
	}

	if _, err := conn.ExecContext(ctx, `
		INSERT INTO providers (id, name, type, base_url) VALUES (1, 'p', 'openai', 'https://api.example')
	`); err != nil {
		t.Fatalf("insert provider: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO models (provider_id, model_id, modality) VALUES (1, 'old-model', 'chat')
	`); err != nil {
		t.Fatalf("insert model: %v", err)
	}

	for _, migration := range migrations {
		if migration.version <= 15 {
			continue
		}
		if err := applyMigration(ctx, conn, migration); err != nil {
			t.Fatalf("apply migration %d: %v", migration.version, err)
		}
	}

	var source string
	if err := conn.QueryRowContext(ctx, `SELECT price_source FROM models WHERE model_id = 'old-model'`).Scan(&source); err != nil {
		t.Fatalf("read price source: %v", err)
	}
	if source != "manual" {
		t.Errorf("price source = %q, want manual for a row created before migration 0016", source)
	}
	if _, err := store.UpsertSyncedModels(ctx, conn, 1, []store.SyncedModel{{ModelID: "old-model", InputPrice: 5, OutputPrice: 7}}); err != nil {
		t.Fatalf("sync after migration: %v", err)
	}
	var input float64
	if err := conn.QueryRowContext(ctx, `SELECT input_price FROM models WHERE model_id = 'old-model'`).Scan(&input); err != nil {
		t.Fatalf("read price after sync: %v", err)
	}
	if input != 0 {
		t.Errorf("input price = %v after sync, want the manual row untouched", input)
	}
}
