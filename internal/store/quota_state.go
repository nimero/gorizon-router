package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"gorizon-router/internal/quota"
)

type quotaStateJSON struct {
	Requests          int64    `json:"requests"`
	Tokens            int64    `json:"tokens"`
	WindowResetsAt    int64    `json:"window_resets_at,omitempty"`
	RemainingRequests *int64   `json:"remaining_requests,omitempty"`
	RemainingTokens   *int64   `json:"remaining_tokens,omitempty"`
	LimitRequests     *int64   `json:"limit_requests,omitempty"`
	LimitTokens       *int64   `json:"limit_tokens,omitempty"`
	ResetsAt          int64    `json:"resets_at,omitempty"`
	Balance           *float64 `json:"balance,omitempty"`
	Currency          string   `json:"currency,omitempty"`
	ObservedAt        int64    `json:"observed_at,omitempty"`
}

// LoadQuotaStates restores the summarized rolling windows saved by the runtime
// persistence worker. Missing or empty quota_state_json rows are skipped.
func LoadQuotaStates(ctx context.Context, conn *sql.DB) (map[int64]quota.Snapshot, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT id, quota_state_json FROM provider_keys
		WHERE quota_state_json IS NOT NULL AND quota_state_json != ''
	`)
	if err != nil {
		return nil, fmt.Errorf("store: query quota states: %w", err)
	}
	defer rows.Close()

	states := map[int64]quota.Snapshot{}
	for rows.Next() {
		var (
			keyID int64
			raw   string
			saved quotaStateJSON
		)
		if err := rows.Scan(&keyID, &raw); err != nil {
			return nil, fmt.Errorf("store: scan quota state: %w", err)
		}
		if err := json.Unmarshal([]byte(raw), &saved); err != nil {
			return nil, fmt.Errorf("store: parse quota state for key %d: %w", keyID, err)
		}
		snap := quota.Snapshot{
			RequestsInWindow: saved.Requests,
			TokensInWindow:   saved.Tokens,
		}
		if saved.WindowResetsAt > 0 {
			snap.WindowResetsAt = time.Unix(saved.WindowResetsAt, 0).UTC()
		}
		snap.Upstream = quota.Observation{
			RemainingRequests: saved.RemainingRequests,
			RemainingTokens:   saved.RemainingTokens,
			LimitRequests:     saved.LimitRequests,
			LimitTokens:       saved.LimitTokens,
			Balance:           saved.Balance,
			Currency:          saved.Currency,
		}
		if saved.ResetsAt > 0 {
			snap.Upstream.ResetsAt = time.Unix(saved.ResetsAt, 0).UTC()
		}
		if saved.ObservedAt > 0 {
			snap.Upstream.At = time.Unix(saved.ObservedAt, 0).UTC()
		}
		states[keyID] = snap
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate quota states: %w", err)
	}
	return states, nil
}
