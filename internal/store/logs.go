package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"gorizon-router/internal/requestlog"
)

// LogFilter narrows the request log history.
type LogFilter struct {
	Limit         int
	ClientKeyID   int64
	ProviderKeyID int64
	Model         string
	Status        int
	CacheOnly     bool
}

// QueryLogs returns recent logs, newest first.
func QueryLogs(ctx context.Context, conn *sql.DB, filter LogFilter) ([]requestlog.Event, error) {
	if filter.Limit <= 0 || filter.Limit > 500 {
		filter.Limit = 100
	}
	query := `
		SELECT created_at, client_key_id, client_key_name, provider_id, provider_key_id,
		       provider_key_name, model_requested, model_used, modality, status_code,
		       is_cache_hit, ttft_ms, duration_ms, prompt_tokens, completion_tokens,
		       saved_tokens, cost_in_base_currency, proxy_used, error_message
		FROM request_logs WHERE 1 = 1`
	args := []any{}
	if filter.ClientKeyID != 0 {
		query += ` AND client_key_id = ?`
		args = append(args, filter.ClientKeyID)
	}
	if filter.ProviderKeyID != 0 {
		query += ` AND provider_key_id = ?`
		args = append(args, filter.ProviderKeyID)
	}
	if filter.Model != "" {
		query += ` AND model_requested = ?`
		args = append(args, filter.Model)
	}
	if filter.Status != 0 {
		query += ` AND status_code = ?`
		args = append(args, filter.Status)
	}
	if filter.CacheOnly {
		query += ` AND is_cache_hit = 1`
	}
	query += ` ORDER BY created_at DESC, id DESC LIMIT ?`
	args = append(args, filter.Limit)

	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: query logs: %w", err)
	}
	defer rows.Close()

	var events []requestlog.Event
	for rows.Next() {
		var (
			event         requestlog.Event
			createdAt     int64
			clientKeyID   sql.NullInt64
			clientKeyName sql.NullString
			providerID    sql.NullInt64
			providerKeyID sql.NullInt64
			providerName  sql.NullString
			modelUsed     string
			ttft          sql.NullInt64
			proxyUsed     sql.NullString
			errorMessage  sql.NullString
			cacheHit      int
		)
		if err := rows.Scan(&createdAt, &clientKeyID, &clientKeyName, &providerID, &providerKeyID,
			&providerName, &event.ModelRequested, &modelUsed, &event.Modality, &event.StatusCode,
			&cacheHit, &ttft, &event.DurationMs, &event.PromptTokens, &event.CompletionTokens,
			&event.SavedTokens, &event.Cost, &proxyUsed, &errorMessage); err != nil {
			return nil, fmt.Errorf("store: scan log: %w", err)
		}
		event.CreatedAt = time.Unix(createdAt, 0).UTC()
		event.ClientKeyID = clientKeyID.Int64
		event.ClientKeyName = clientKeyName.String
		event.ProviderID = providerID.Int64
		event.ProviderKeyID = providerKeyID.Int64
		event.ProviderKeyName = providerName.String
		event.ModelUsed = modelUsed
		event.CacheHit = cacheHit == 1
		event.TTFTms = ttft.Int64
		event.ProxyUsed = proxyUsed.String
		event.ErrorMessage = errorMessage.String
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate logs: %w", err)
	}
	return events, nil
}
