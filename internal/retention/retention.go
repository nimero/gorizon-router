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

// Clean runs one pass at the given instant. Logs fold one day per transaction
// and are deleted in the same transaction, so a crash replays that day
// instead of double counting it.
func Clean(ctx context.Context, conn *sql.DB, now time.Time) (Result, error) {
	cutoff := now.Add(-LogRetention).Unix()
	var result Result
	for {
		archived, err := foldDay(ctx, conn, cutoff)
		if err != nil {
			return Result{}, err
		}
		if archived == 0 {
			break
		}
		result.ArchivedLogs += archived
	}

	purged, err := purgeInChunks(ctx, conn,
		`DELETE FROM response_cache WHERE rowid IN (
			SELECT rowid FROM response_cache WHERE expires_at < ? LIMIT 5000
		)`, now.Unix())
	if err != nil {
		return Result{}, fmt.Errorf("retention: purge expired cache: %w", err)
	}
	result.CachePurged = purged

	tasks, err := purgeInChunks(ctx, conn,
		`DELETE FROM video_tasks WHERE rowid IN (
			SELECT rowid FROM video_tasks WHERE created_at < ? LIMIT 5000
		)`, now.Add(-VideoTaskRetention).Unix())
	if err != nil {
		return Result{}, fmt.Errorf("retention: purge old video tasks: %w", err)
	}
	result.VideoTasksPurged = tasks
	return result, nil
}

func foldDay(ctx context.Context, conn *sql.DB, cutoff int64) (int64, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("retention: begin: %w", err)
	}
	defer tx.Rollback()

	var day sql.NullString
	if err := tx.QueryRowContext(ctx,
		`SELECT MIN(date(created_at, 'unixepoch')) FROM request_logs WHERE created_at < ?`,
		cutoff).Scan(&day); err != nil {
		return 0, fmt.Errorf("retention: find the oldest log day: %w", err)
	}
	if !day.Valid {
		return 0, nil
	}
	if _, err := tx.ExecContext(ctx, foldDaySQL, cutoff, day.String); err != nil {
		return 0, fmt.Errorf("retention: fold logs into daily_stats: %w", err)
	}
	deleted, err := tx.ExecContext(ctx,
		`DELETE FROM request_logs WHERE created_at < ? AND date(created_at, 'unixepoch') = ?`,
		cutoff, day.String)
	if err != nil {
		return 0, fmt.Errorf("retention: delete old logs: %w", err)
	}
	archived, err := deleted.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("retention: count deleted logs: %w", err)
	}
	if archived == 0 {
		return 0, fmt.Errorf("retention: day %s folded but nothing deleted", day.String)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("retention: commit: %w", err)
	}
	return archived, nil
}

func purgeInChunks(ctx context.Context, conn *sql.DB, query string, arg any) (int64, error) {
	var total int64
	for {
		result, err := conn.ExecContext(ctx, query, arg)
		if err != nil {
			return total, err
		}
		removed, err := result.RowsAffected()
		if err != nil {
			return total, err
		}
		total += removed
		if removed < 5000 {
			return total, nil
		}
	}
}

// foldDaySQL adds one day's expiring log totals into daily_stats.
const foldDaySQL = `
INSERT INTO daily_stats (
    day, client_key_id, requests, prompt_tokens, completion_tokens,
    saved_tokens, cost_in_base_currency, saved_cost
)
SELECT date(created_at, 'unixepoch'),
       COALESCE(client_key_id, 0),
       COUNT(*),
       COALESCE(SUM(prompt_tokens), 0),
       COALESCE(SUM(completion_tokens), 0),
       COALESCE(SUM(saved_tokens), 0),
       COALESCE(SUM(cost_in_base_currency), 0),
       COALESCE(SUM(saved_cost), 0)
FROM request_logs
WHERE created_at < ? AND date(created_at, 'unixepoch') = ?
GROUP BY 1, 2
ON CONFLICT (day, client_key_id) DO UPDATE SET
    requests              = requests + excluded.requests,
    prompt_tokens         = prompt_tokens + excluded.prompt_tokens,
    completion_tokens     = completion_tokens + excluded.completion_tokens,
    saved_tokens          = saved_tokens + excluded.saved_tokens,
    cost_in_base_currency = cost_in_base_currency + excluded.cost_in_base_currency,
    saved_cost            = saved_cost + excluded.saved_cost
`
