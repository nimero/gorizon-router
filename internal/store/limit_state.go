package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"gorizon-router/internal/ratelimit"
)

// LoadLimitStates reads the client rate-limit windows saved by the runtime
// persistence worker.
func LoadLimitStates(ctx context.Context, conn *sql.DB) (map[int64]ratelimit.State, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT id, limit_state_json FROM client_keys
		WHERE limit_state_json IS NOT NULL AND limit_state_json != ''
	`)
	if err != nil {
		return nil, fmt.Errorf("store: query limit states: %w", err)
	}
	defer rows.Close()

	states := map[int64]ratelimit.State{}
	for rows.Next() {
		var (
			keyID int64
			raw   string
			state ratelimit.State
		)
		if err := rows.Scan(&keyID, &raw); err != nil {
			return nil, fmt.Errorf("store: scan limit state: %w", err)
		}
		if err := json.Unmarshal([]byte(raw), &state); err != nil {
			return nil, fmt.Errorf("store: parse limit state for key %d: %w", keyID, err)
		}
		states[keyID] = state
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate limit states: %w", err)
	}
	return states, nil
}
