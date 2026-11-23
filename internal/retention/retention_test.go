package retention_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"gorizon-router/internal/db"
	"gorizon-router/internal/retention"
)

// fixedNow keeps day boundaries and the rolling cutoff deterministic.
var fixedNow = time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)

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

func insertLog(t *testing.T, conn *sql.DB, createdAt time.Time, clientKeyID any, prompt, completion, saved int64, cost float64) {
	t.Helper()
	if _, err := conn.Exec(`
		INSERT INTO request_logs (
			created_at, client_key_id, model_requested, model_used,
			modality, status_code, prompt_tokens, completion_tokens,
			saved_tokens, cost_in_base_currency
		) VALUES (?, ?, 'm', 'm', 'chat', 200, ?, ?, ?, ?)
	`, createdAt.Unix(), clientKeyID, prompt, completion, saved, cost); err != nil {
		t.Fatalf("insert log: %v", err)
	}
}

func insertVideoTask(t *testing.T, conn *sql.DB, id string, createdAt time.Time) {
	t.Helper()
	if _, err := conn.Exec(`
		INSERT INTO providers (id, name, type, base_url) VALUES (1, 'p', 'openai', 'https://api.example')
		ON CONFLICT (id) DO NOTHING
	`); err != nil {
		t.Fatalf("insert provider: %v", err)
	}
	if _, err := conn.Exec(`
		INSERT INTO provider_keys (id, provider_id, name, api_key_or_token) VALUES (1, 1, 'k', 'sk-test')
		ON CONFLICT (id) DO NOTHING
	`); err != nil {
		t.Fatalf("insert provider key: %v", err)
	}
	if _, err := conn.Exec(`
		INSERT INTO client_keys (id, name, key_hash, key_prefix) VALUES (1, 'test', 'test-hash', 'sk-grzn-test')
		ON CONFLICT (id) DO NOTHING
	`); err != nil {
		t.Fatalf("insert client key: %v", err)
	}
	if _, err := conn.Exec(`
		INSERT INTO video_tasks (task_id, client_key_id, provider_id, provider_key_id, upstream_task_id, created_at)
		VALUES (?, 1, 1, 1, ?, ?)
	`, id, id, createdAt.Unix()); err != nil {
		t.Fatalf("insert video task: %v", err)
	}
}

func insertCache(t *testing.T, conn *sql.DB, hash string, expiresAt time.Time) {
	t.Helper()
	if _, err := conn.Exec(`
		INSERT INTO client_keys (id, name, key_hash, key_prefix)
		VALUES (1, 'test', 'test-hash', 'sk-grzn-test')
		ON CONFLICT (id) DO NOTHING
	`); err != nil {
		t.Fatalf("insert client key: %v", err)
	}
	if _, err := conn.Exec(`
		INSERT INTO response_cache (client_key_id, hash, model, modality, response_blob, created_at, expires_at)
		VALUES (1, ?, 'm', 'chat', x'00', ?, ?)
	`, hash, expiresAt.Add(-time.Hour).Unix(), expiresAt.Unix()); err != nil {
		t.Fatalf("insert cache row: %v", err)
	}
}

type dailyRow struct {
	Day        string
	ClientKey  int64
	Requests   int64
	Prompt     int64
	Completion int64
	Saved      int64
	Cost       float64
}

func dailyStats(t *testing.T, conn *sql.DB) []dailyRow {
	t.Helper()
	rows, err := conn.Query(`
		SELECT day, client_key_id, requests, prompt_tokens, completion_tokens,
		       saved_tokens, cost_in_base_currency
		FROM daily_stats
		ORDER BY day, client_key_id
	`)
	if err != nil {
		t.Fatalf("query daily_stats: %v", err)
	}
	defer rows.Close()

	var stats []dailyRow
	for rows.Next() {
		var r dailyRow
		if err := rows.Scan(&r.Day, &r.ClientKey, &r.Requests, &r.Prompt, &r.Completion, &r.Saved, &r.Cost); err != nil {
			t.Fatalf("scan daily_stats: %v", err)
		}
		stats = append(stats, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate daily_stats: %v", err)
	}
	return stats
}

func count(t *testing.T, conn *sql.DB, table string) int64 {
	t.Helper()
	var n int64
	if err := conn.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

// Logs past seven days fold into daily_stats once and are deleted; expired cache rows go.
func TestCleanArchivesOldLogsAndPurgesCache(t *testing.T) {
	conn := migrate(t)

	insertLog(t, conn, fixedNow.Add(-8*24*time.Hour), int64(1), 100, 50, 10, 0.25)
	insertLog(t, conn, fixedNow.Add(-7*24*time.Hour-time.Hour), int64(1), 20, 5, 0, 0.05)
	insertLog(t, conn, fixedNow.Add(-9*24*time.Hour), nil, 1, 2, 3, 0.01) // no client key
	insertLog(t, conn, fixedNow.Add(-time.Hour), int64(1), 7, 8, 9, 0.10)
	insertLog(t, conn, fixedNow.Add(-7*24*time.Hour+time.Hour), int64(1), 30, 40, 0, 1.0) // just inside the TTL

	insertCache(t, conn, "expired", fixedNow.Add(-time.Minute))
	insertCache(t, conn, "live", fixedNow.Add(time.Hour))
	insertVideoTask(t, conn, "old-video", fixedNow.Add(-31*24*time.Hour))
	insertVideoTask(t, conn, "recent-video", fixedNow.Add(-24*time.Hour))

	result, err := retention.Clean(context.Background(), conn, fixedNow)
	if err != nil {
		t.Fatalf("Clean: %v", err)
	}

	if result.ArchivedLogs != 3 {
		t.Errorf("ArchivedLogs = %d, want 3", result.ArchivedLogs)
	}
	if result.CachePurged != 1 {
		t.Errorf("CachePurged = %d, want 1", result.CachePurged)
	}
	if result.VideoTasksPurged != 1 {
		t.Errorf("VideoTasksPurged = %d, want 1", result.VideoTasksPurged)
	}
	if got := count(t, conn, "video_tasks"); got != 1 {
		t.Errorf("video_tasks = %d, want the recent row", got)
	}
	if got := count(t, conn, "request_logs"); got != 2 {
		t.Errorf("request_logs = %d, want 2 recent rows", got)
	}
	if got := count(t, conn, "response_cache"); got != 1 {
		t.Errorf("response_cache = %d, want the live row", got)
	}

	want := []dailyRow{
		{Day: "2026-11-03", ClientKey: 0, Requests: 1, Prompt: 1, Completion: 2, Saved: 3, Cost: 0.01},
		{Day: "2026-11-04", ClientKey: 1, Requests: 1, Prompt: 100, Completion: 50, Saved: 10, Cost: 0.25},
		{Day: "2026-11-05", ClientKey: 1, Requests: 1, Prompt: 20, Completion: 5, Cost: 0.05},
	}
	got := dailyStats(t, conn)
	if len(got) != len(want) {
		t.Fatalf("daily_stats rows = %d, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("daily_stats[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// A repeated pass changes nothing; a later pass adds the rest of a split day.
func TestCleanIsIdempotentAndAccumulatesSplitDays(t *testing.T) {
	conn := migrate(t)

	insertLog(t, conn, fixedNow.Add(-8*24*time.Hour), int64(1), 100, 50, 10, 0.25)
	insertLog(t, conn, fixedNow.Add(-7*24*time.Hour-time.Hour), int64(1), 20, 5, 0, 0.05)
	insertLog(t, conn, fixedNow.Add(-7*24*time.Hour+time.Hour), int64(1), 30, 40, 0, 1.0)

	if _, err := retention.Clean(context.Background(), conn, fixedNow); err != nil {
		t.Fatalf("first Clean: %v", err)
	}
	if _, err := retention.Clean(context.Background(), conn, fixedNow); err != nil {
		t.Fatalf("second Clean: %v", err)
	}
	if got := dailyStats(t, conn); len(got) != 2 || got[1].Requests != 1 {
		t.Fatalf("after repeated Clean: %+v, want unchanged stats with one request on 2026-11-05", got)
	}

	later := fixedNow.Add(2 * time.Hour) // cutoff now 2026-11-05 14:00
	result, err := retention.Clean(context.Background(), conn, later)
	if err != nil {
		t.Fatalf("later Clean: %v", err)
	}
	if result.ArchivedLogs != 1 {
		t.Errorf("ArchivedLogs = %d, want 1", result.ArchivedLogs)
	}

	got := dailyStats(t, conn)
	if len(got) != 2 {
		t.Fatalf("daily_stats rows = %d, want 2", len(got))
	}
	row := got[1]
	if row.Day != "2026-11-05" || row.Requests != 2 || row.Prompt != 50 || row.Completion != 45 || row.Cost != 1.05 {
		t.Errorf("accumulated row = %+v, want requests=2 prompt=50 completion=45 cost=1.05", row)
	}
}

func TestCleanFoldsSavedCost(t *testing.T) {
	conn := migrate(t)
	if _, err := conn.Exec(`
		INSERT INTO request_logs (
			created_at, client_key_id, model_requested, model_used,
			modality, status_code, saved_tokens, saved_cost
		) VALUES (?, 1, 'm', 'm', 'chat', 200, 5, 2.5)
	`, fixedNow.Add(-8*24*time.Hour).Unix()); err != nil {
		t.Fatalf("insert log: %v", err)
	}
	if _, err := retention.Clean(context.Background(), conn, fixedNow); err != nil {
		t.Fatalf("Clean: %v", err)
	}
	var saved float64
	if err := conn.QueryRow(`SELECT saved_cost FROM daily_stats WHERE client_key_id = 1`).Scan(&saved); err != nil {
		t.Fatalf("read saved_cost: %v", err)
	}
	if saved != 2.5 {
		t.Errorf("saved_cost = %v, want 2.5", saved)
	}
}

func TestCleanFoldsLargeDayInChunks(t *testing.T) {
	conn := migrate(t)
	tx, err := conn.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	stmt, err := tx.Prepare(`
		INSERT INTO request_logs (
			created_at, client_key_id, model_requested, model_used,
			modality, status_code, prompt_tokens, completion_tokens,
			saved_tokens, cost_in_base_currency
		) VALUES (?, 1, 'm', 'm', 'chat', 200, 1, 2, 0, 0.01)
	`)
	if err != nil {
		tx.Rollback()
		t.Fatalf("prepare: %v", err)
	}
	base := fixedNow.Add(-8 * 24 * time.Hour)
	for i := 0; i < 5001; i++ {
		if _, err := stmt.Exec(base.Add(time.Duration(i) * time.Second).Unix()); err != nil {
			stmt.Close()
			tx.Rollback()
			t.Fatalf("insert %d: %v", i, err)
		}
	}
	stmt.Close()
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	result, err := retention.Clean(context.Background(), conn, fixedNow)
	if err != nil {
		t.Fatalf("Clean: %v", err)
	}
	if result.ArchivedLogs != 5001 {
		t.Errorf("ArchivedLogs = %d, want 5001", result.ArchivedLogs)
	}
	if got := count(t, conn, "request_logs"); got != 0 {
		t.Errorf("request_logs = %d, want 0", got)
	}
	var requests int64
	if err := conn.QueryRow(`SELECT requests FROM daily_stats WHERE client_key_id = 1`).Scan(&requests); err != nil {
		t.Fatalf("read daily_stats: %v", err)
	}
	if requests != 5001 {
		t.Errorf("daily requests = %d, want 5001", requests)
	}
}

func TestCleanOnEmptyDatabase(t *testing.T) {
	conn := migrate(t)

	result, err := retention.Clean(context.Background(), conn, fixedNow)
	if err != nil {
		t.Fatalf("Clean: %v", err)
	}
	if result != (retention.Result{}) {
		t.Errorf("result = %+v, want zero", result)
	}
}
