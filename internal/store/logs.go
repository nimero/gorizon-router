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
	ClientIP      string
	RequestID     string
	Status        int
	CacheOnly     bool
}

// QueryLogs returns recent logs, newest first.
func QueryLogs(ctx context.Context, conn *sql.DB, filter LogFilter) ([]requestlog.Event, error) {
	if filter.Limit <= 0 {
		filter.Limit = 100
	}
	if filter.Limit > 500 {
		filter.Limit = 500
	}
	query := `
		SELECT l.id, l.request_id, l.created_at, l.client_key_id, l.client_key_name, l.client_ip, l.provider_id,
		       COALESCE(p.name, ''), l.provider_key_id, l.provider_key_name, l.sub_provider,
		       l.model_requested, l.model_used, l.route_reason, l.fallback_trail, l.modality, l.is_stream, l.status_code,
		       l.is_cache_hit, l.ttft_ms, l.duration_ms, l.prompt_tokens, l.completion_tokens,
		       l.saved_tokens, l.cost_in_base_currency, l.saved_cost, l.proxy_used, l.error_message
		FROM request_logs l
		LEFT JOIN providers p ON p.id = l.provider_id
		WHERE 1 = 1`
	args := []any{}
	if filter.ClientKeyID != 0 {
		query += ` AND l.client_key_id = ?`
		args = append(args, filter.ClientKeyID)
	}
	if filter.ProviderKeyID != 0 {
		query += ` AND l.provider_key_id = ?`
		args = append(args, filter.ProviderKeyID)
	}
	if filter.Model != "" {
		query += ` AND l.model_requested = ?`
		args = append(args, filter.Model)
	}
	if filter.ClientIP != "" {
		query += ` AND l.client_ip = ?`
		args = append(args, filter.ClientIP)
	}
	if filter.RequestID != "" {
		query += ` AND l.request_id = ?`
		args = append(args, filter.RequestID)
	}
	if filter.Status != 0 {
		query += ` AND l.status_code = ?`
		args = append(args, filter.Status)
	}
	if filter.CacheOnly {
		query += ` AND l.is_cache_hit = 1`
	}
	query += ` ORDER BY l.created_at DESC, l.id DESC LIMIT ?`
	args = append(args, filter.Limit)

	rows, err := conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: query logs: %w", err)
	}
	defer rows.Close()

	var events []requestlog.Event
	for rows.Next() {
		var (
			event           requestlog.Event
			createdAt       int64
			requestID       sql.NullString
			clientKeyID     sql.NullInt64
			clientKeyName   sql.NullString
			clientIP        sql.NullString
			providerID      sql.NullInt64
			providerName    string
			providerKeyID   sql.NullInt64
			providerKeyName sql.NullString
			subProvider     sql.NullString
			modelUsed       string
			routeReason     sql.NullString
			fallbackTrail   sql.NullString
			isStream        int
			ttft            sql.NullInt64
			proxyUsed       sql.NullString
			errorMessage    sql.NullString
			cacheHit        int
		)
		if err := rows.Scan(&event.ID, &requestID, &createdAt, &clientKeyID, &clientKeyName, &clientIP, &providerID,
			&providerName, &providerKeyID, &providerKeyName, &subProvider, &event.ModelRequested, &modelUsed,
			&routeReason, &fallbackTrail, &event.Modality, &isStream, &event.StatusCode, &cacheHit, &ttft, &event.DurationMs,
			&event.PromptTokens, &event.CompletionTokens, &event.SavedTokens, &event.Cost,
			&event.SavedCost, &proxyUsed, &errorMessage); err != nil {
			return nil, fmt.Errorf("store: scan log: %w", err)
		}
		event.RequestID = requestID.String
		event.CreatedAt = time.Unix(createdAt, 0).UTC()
		event.ClientKeyID = clientKeyID.Int64
		event.ClientKeyName = clientKeyName.String
		event.ClientIP = clientIP.String
		event.ProviderID = providerID.Int64
		event.ProviderName = providerName
		event.ProviderKeyID = providerKeyID.Int64
		event.ProviderKeyName = providerKeyName.String
		event.SubProvider = subProvider.String
		event.ModelUsed = modelUsed
		event.RouteReason = routeReason.String
		event.FallbackTrail = fallbackTrail.String
		event.Stream = isStream == 1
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
