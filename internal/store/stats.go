package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// UsageRow is the total of one client key or model over a period.
type UsageRow struct {
	Name             string
	Requests         int64
	PromptTokens     int64
	CompletionTokens int64
	Cost             float64
}

// A name that never reached a provider is whatever the client typed, so those
// rows share one empty model and cannot grow the daily table without bound.
//
// Logs younger than the retention age are still raw; older ones live in the
// daily tables. A row is in exactly one of the two, so their sum is the total.
const usageByKeyQuery = `
	SELECT COALESCE(k.name, CASE WHEN u.id = 0 THEN '' ELSE '#' || u.id END),
	       SUM(u.requests), SUM(u.prompt), SUM(u.completion), SUM(u.cost)
	FROM (
		SELECT COALESCE(client_key_id, 0) AS id, 1 AS requests, prompt_tokens AS prompt,
		       completion_tokens AS completion, cost_in_base_currency AS cost
		FROM request_logs WHERE created_at >= ?
		UNION ALL
		SELECT client_key_id, requests, prompt_tokens, completion_tokens, cost_in_base_currency
		FROM daily_stats WHERE day >= ?
	) AS u
	LEFT JOIN client_keys k ON k.id = u.id
	GROUP BY u.id
	ORDER BY SUM(u.cost) DESC, SUM(u.requests) DESC`

const usageByModelQuery = `
	SELECT model, SUM(requests), SUM(prompt), SUM(completion), SUM(cost)
	FROM (
		SELECT CASE WHEN model_used <> '' OR is_cache_hit = 1 THEN model_requested ELSE '' END AS model, 1 AS requests, prompt_tokens AS prompt,
		       completion_tokens AS completion, cost_in_base_currency AS cost
		FROM request_logs WHERE created_at >= ?
		UNION ALL
		SELECT model, requests, prompt_tokens, completion_tokens, cost_in_base_currency
		FROM daily_model_stats WHERE day >= ?
	)
	GROUP BY model
	ORDER BY SUM(cost) DESC, SUM(requests) DESC`

// Usage sums the last days calendar days (UTC), today included, by client key
// and by requested model.
func Usage(ctx context.Context, conn *sql.DB, now time.Time, days int) (keys, models []UsageRow, err error) {
	from := now.UTC().Truncate(24*time.Hour).AddDate(0, 0, 1-days)
	if keys, err = usageRows(ctx, conn, usageByKeyQuery, from); err != nil {
		return nil, nil, err
	}
	models, err = usageRows(ctx, conn, usageByModelQuery, from)
	return keys, models, err
}

func usageRows(ctx context.Context, conn *sql.DB, query string, from time.Time) ([]UsageRow, error) {
	rows, err := conn.QueryContext(ctx, query, from.Unix(), from.Format("2006-01-02"))
	if err != nil {
		return nil, fmt.Errorf("store: query usage: %w", err)
	}
	defer rows.Close()
	out := []UsageRow{}
	for rows.Next() {
		var row UsageRow
		if err := rows.Scan(&row.Name, &row.Requests, &row.PromptTokens, &row.CompletionTokens, &row.Cost); err != nil {
			return nil, fmt.Errorf("store: scan usage: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate usage: %w", err)
	}
	return out, nil
}
