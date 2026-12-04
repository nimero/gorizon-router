// Package retention enforces storage TTLs: old logs fold into daily_stats and expired cache rows are dropped.
package retention

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// LogRetention is the strict log TTL required by the specification.
const LogRetention = 7 * 24 * time.Hour

// VideoTaskRetention keeps polling mappings long enough for slow video jobs.
const VideoTaskRetention = 30 * 24 * time.Hour

const retentionChunk = 5000

// Result reports one cleanup pass.
type Result struct {
	ArchivedLogs     int64 // request_logs rows folded into daily_stats and deleted
	CachePurged      int64 // response_cache rows deleted
	VideoTasksPurged int64 // video_tasks rows older than VideoTaskRetention
}

// Clean folds old logs a bounded chunk at a time and deletes those rows in the
// same transaction, so a crash replays the chunk without double counting.
func Clean(ctx context.Context, conn *sql.DB, now time.Time) (Result, error) {
	cutoff := now.Add(-LogRetention).Unix()
	var result Result
	for {
		archived, err := foldChunk(ctx, conn, cutoff)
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

type dailyTotals struct {
	requests   int64
	prompt     int64
	completion int64
	saved      int64
	cost       float64
	savedCost  float64
}

// foldChunkQuery keeps the created_at range sargable so the day scan uses
// idx_request_logs_created_at instead of a full table scan with date().
const foldChunkQuery = `
	SELECT rowid, client_key_id, prompt_tokens, completion_tokens,
	       saved_tokens, cost_in_base_currency, saved_cost,
	       CASE WHEN model_used <> '' OR is_cache_hit = 1 THEN model_requested ELSE '' END
	FROM request_logs
	WHERE created_at >= ? AND created_at < ?
	ORDER BY rowid
	LIMIT ?
`

func foldChunk(ctx context.Context, conn *sql.DB, cutoff int64) (int64, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("retention: begin: %w", err)
	}
	defer tx.Rollback()

	var oldest sql.NullInt64
	if err := tx.QueryRowContext(ctx,
		`SELECT MIN(created_at) FROM request_logs WHERE created_at < ?`,
		cutoff).Scan(&oldest); err != nil {
		return 0, fmt.Errorf("retention: find the oldest log day: %w", err)
	}
	if !oldest.Valid {
		return 0, nil
	}
	dayStart := time.Unix(oldest.Int64, 0).UTC().Truncate(24 * time.Hour)
	dayEnd := dayStart.Add(24 * time.Hour)
	upper := dayEnd.Unix()
	if upper > cutoff {
		upper = cutoff
	}
	if upper <= dayStart.Unix() {
		return 0, nil
	}

	rows, err := tx.QueryContext(ctx, foldChunkQuery, dayStart.Unix(), upper, retentionChunk)
	if err != nil {
		return 0, fmt.Errorf("retention: query log chunk: %w", err)
	}
	totals := map[int64]*dailyTotals{}
	models := map[string]*dailyTotals{}
	var ids []int64
	for rows.Next() {
		var (
			id         int64
			clientKey  sql.NullInt64
			prompt     int64
			completion int64
			saved      int64
			cost       float64
			savedCost  float64
			model      string
		)
		if err := rows.Scan(&id, &clientKey, &prompt, &completion, &saved, &cost, &savedCost, &model); err != nil {
			rows.Close()
			return 0, fmt.Errorf("retention: scan log chunk: %w", err)
		}
		ids = append(ids, id)
		key := int64(0)
		if clientKey.Valid {
			key = clientKey.Int64
		}
		total := totals[key]
		if total == nil {
			total = &dailyTotals{}
			totals[key] = total
		}
		total.requests++
		total.prompt += prompt
		total.completion += completion
		total.saved += saved
		total.cost += cost
		total.savedCost += savedCost
		byModel := models[model]
		if byModel == nil {
			byModel = &dailyTotals{}
			models[model] = byModel
		}
		byModel.requests++
		byModel.prompt += prompt
		byModel.completion += completion
		byModel.cost += cost
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, fmt.Errorf("retention: iterate log chunk: %w", err)
	}
	if err := rows.Close(); err != nil {
		return 0, fmt.Errorf("retention: close log chunk: %w", err)
	}
	if len(ids) == 0 {
		return 0, nil
	}

	day := dayStart.Format("2006-01-02")
	for key, total := range totals {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO daily_stats (
				day, client_key_id, requests, prompt_tokens, completion_tokens,
				saved_tokens, cost_in_base_currency, saved_cost
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (day, client_key_id) DO UPDATE SET
				requests              = requests + excluded.requests,
				prompt_tokens         = prompt_tokens + excluded.prompt_tokens,
				completion_tokens     = completion_tokens + excluded.completion_tokens,
				saved_tokens          = saved_tokens + excluded.saved_tokens,
				cost_in_base_currency = cost_in_base_currency + excluded.cost_in_base_currency,
				saved_cost            = saved_cost + excluded.saved_cost
		`, day, key, total.requests, total.prompt, total.completion,
			total.saved, total.cost, total.savedCost); err != nil {
			return 0, fmt.Errorf("retention: fold logs into daily_stats: %w", err)
		}
	}

	for model, total := range models {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO daily_model_stats (day, model, requests, prompt_tokens, completion_tokens, cost_in_base_currency)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (day, model) DO UPDATE SET
				requests              = requests + excluded.requests,
				prompt_tokens         = prompt_tokens + excluded.prompt_tokens,
				completion_tokens     = completion_tokens + excluded.completion_tokens,
				cost_in_base_currency = cost_in_base_currency + excluded.cost_in_base_currency
		`, day, model, total.requests, total.prompt, total.completion, total.cost); err != nil {
			return 0, fmt.Errorf("retention: fold logs into daily_model_stats: %w", err)
		}
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	deleted, err := tx.ExecContext(ctx,
		`DELETE FROM request_logs WHERE rowid IN (`+placeholders+`)`, args...)
	if err != nil {
		return 0, fmt.Errorf("retention: delete old logs: %w", err)
	}
	archived, err := deleted.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("retention: count deleted logs: %w", err)
	}
	if archived != int64(len(ids)) {
		return 0, fmt.Errorf("retention: deleted %d of %d folded logs", archived, len(ids))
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
		if removed < retentionChunk {
			return total, nil
		}
	}
}
