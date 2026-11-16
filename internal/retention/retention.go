// Package retention enforces storage TTLs: old logs fold into daily_stats and expired cache rows are dropped.
package retention

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// LogRetention is the strict log TTL required by the specification.
const LogRetention = 7 * 24 * time.Hour

// VideoTaskRetention keeps polling mappings long enough for slow video jobs.
const VideoTaskRetention = 30 * 24 * time.Hour

// Result reports one cleanup pass.
type Result struct {
	ArchivedLogs     int64 // request_logs rows folded into daily_stats and deleted
	CachePurged      int64 // response_cache rows deleted
	VideoTasksPurged int64 // video_tasks rows older than VideoTaskRetention
}

// Clean runs one pass at the given instant in a single transaction, so a
// crash replays the whole pass instead of double counting.
func Clean(ctx context.Context, conn *sql.DB, now time.Time) (Result, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return Result{}, fmt.Errorf("retention: begin: %w", err)
	}
	defer tx.Rollback()

	cutoff := now.Add(-LogRetention).Unix()
	if _, err := tx.ExecContext(ctx, foldLogsSQL, cutoff); err != nil {
		return Result{}, fmt.Errorf("retention: fold logs into daily_stats: %w", err)
	}

	deleted, err := tx.ExecContext(ctx, `DELETE FROM request_logs WHERE created_at < ?`, cutoff)
	if err != nil {
		return Result{}, fmt.Errorf("retention: delete old logs: %w", err)
	}
	archived, err := deleted.RowsAffected()
	if err != nil {
		return Result{}, fmt.Errorf("retention: count deleted logs: %w", err)
	}

	purged, err := tx.ExecContext(ctx, `DELETE FROM response_cache WHERE expires_at < ?`, now.Unix())
	if err != nil {
		return Result{}, fmt.Errorf("retention: purge expired cache: %w", err)
	}
	cachePurged, err := purged.RowsAffected()
	if err != nil {
		return Result{}, fmt.Errorf("retention: count purged cache rows: %w", err)
	}

	purgedTasks, err := tx.ExecContext(ctx, `DELETE FROM video_tasks WHERE created_at < ?`,
		now.Add(-VideoTaskRetention).Unix())
	if err != nil {
		return Result{}, fmt.Errorf("retention: purge old video tasks: %w", err)
	}
	videoTasksPurged, err := purgedTasks.RowsAffected()
	if err != nil {
		return Result{}, fmt.Errorf("retention: count purged video tasks: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return Result{}, fmt.Errorf("retention: commit: %w", err)
	}
	return Result{ArchivedLogs: archived, CachePurged: cachePurged, VideoTasksPurged: videoTasksPurged}, nil
}

// foldLogsSQL adds expiring log totals into daily_stats. ON CONFLICT accumulates across passes.
const foldLogsSQL = `
INSERT INTO daily_stats (
    day, client_key_id, requests, prompt_tokens, completion_tokens,
    saved_tokens, cost_in_base_currency
)
SELECT date(created_at, 'unixepoch'),
       COALESCE(client_key_id, 0),
       COUNT(*),
       COALESCE(SUM(prompt_tokens), 0),
       COALESCE(SUM(completion_tokens), 0),
       COALESCE(SUM(saved_tokens), 0),
       COALESCE(SUM(cost_in_base_currency), 0)
FROM request_logs
WHERE created_at < ?
GROUP BY 1, 2
ON CONFLICT (day, client_key_id) DO UPDATE SET
    requests              = requests + excluded.requests,
    prompt_tokens         = prompt_tokens + excluded.prompt_tokens,
    completion_tokens     = completion_tokens + excluded.completion_tokens,
    saved_tokens          = saved_tokens + excluded.saved_tokens,
    cost_in_base_currency = cost_in_base_currency + excluded.cost_in_base_currency
`
