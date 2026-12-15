package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"time"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

type migration struct {
	version int
	name    string
}

// migrations is append-only: a shipped version never changes, new schema
// lands as the next numbered file in migrations/.
var migrations = []migration{
	{version: 1, name: "0001_init.sql"},
	{version: 2, name: "0002_daily_stats.sql"},
	{version: 3, name: "0003_response_cache_content_type.sql"},
	{version: 4, name: "0004_video_tasks.sql"},
	{version: 5, name: "0005_model_modalities.sql"},
	{version: 6, name: "0006_response_cache_client_key.sql"},
	{version: 7, name: "0007_response_cache_budget.sql"},
	{version: 8, name: "0008_video_tasks_lifecycle.sql"},
	{version: 9, name: "0009_client_key_budget_window.sql"},
	{version: 10, name: "0010_kill_switch_pool_guard.sql"},
	{version: 11, name: "0011_security_and_routing.sql"},
	{version: 12, name: "0012_provider_compat.sql"},
	{version: 13, name: "0013_daily_stats_saved_cost.sql"},
	{version: 14, name: "0014_request_log_indexes.sql"},
	{version: 15, name: "0015_model_price_source.sql"},
	{version: 16, name: "0016_model_price_source_manual.sql"},
	{version: 17, name: "0017_provider_api_protocol.sql"},
	{version: 18, name: "0018_provider_supports_responses.sql"},
	{version: 19, name: "0019_request_log_request_id.sql"},
	{version: 20, name: "0020_request_log_route_reason.sql"},
	{version: 21, name: "0021_provider_price_currency.sql"},
	{version: 22, name: "0022_provider_balance_probe.sql"},
	{version: 23, name: "0023_client_limit_state.sql"},
	{version: 24, name: "0024_client_key_expiry.sql"},
	{version: 25, name: "0025_daily_model_stats.sql"},
	{version: 26, name: "0026_request_log_fallback_trail.sql"},
	{version: 27, name: "0027_model_upstream_info.sql"},
	{version: 28, name: "0028_provider_priority.sql"},
}

// LatestVersion is the schema version a fully migrated database carries.
func LatestVersion() int {
	if len(migrations) == 0 {
		return 0
	}
	return migrations[len(migrations)-1].version
}

// Migrate applies pending migrations, each in its own transaction. Applied
// versions are skipped, so running it again is safe after a crash.
func Migrate(ctx context.Context, conn *sql.DB) error {
	if _, err := conn.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    INTEGER PRIMARY KEY,
			name       TEXT    NOT NULL,
			applied_at INTEGER NOT NULL
		) STRICT
	`); err != nil {
		return fmt.Errorf("db: create schema_migrations: %w", err)
	}

	var current int
	if err := conn.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`,
	).Scan(&current); err != nil {
		return fmt.Errorf("db: read schema version: %w", err)
	}

	for _, m := range migrations {
		if m.version <= current {
			continue
		}
		if err := applyMigration(ctx, conn, m); err != nil {
			return err
		}
	}
	return nil
}

func applyMigration(ctx context.Context, conn *sql.DB, m migration) error {
	body, err := migrationFS.ReadFile("migrations/" + m.name)
	if err != nil {
		return fmt.Errorf("db: read migration %d: %w", m.version, err)
	}

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("db: begin migration %d: %w", m.version, err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, string(body)); err != nil {
		return fmt.Errorf("db: apply migration %d (%s): %w", m.version, m.name, err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)`,
		m.version, m.name, time.Now().Unix(),
	); err != nil {
		return fmt.Errorf("db: record migration %d: %w", m.version, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("db: commit migration %d: %w", m.version, err)
	}
	return nil
}
