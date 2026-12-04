// Package runtimepersist writes key status and summarized quota windows to
// SQLite on a timer. The request path never waits for this writer.
package runtimepersist

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"gorizon-router/internal/budget"
	"gorizon-router/internal/keypool"
	"gorizon-router/internal/quota"
	"gorizon-router/internal/ratelimit"
)

// DefaultInterval is how often runtime state is flushed.
const DefaultInterval = 15 * time.Second

type keyRecord struct {
	status   string
	cooldown int64
	lastUsed int64
}

type budgetRecord struct {
	used  float64
	start int64
}

type quotaRecord struct {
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

// Writer periodically persists key lifecycle and quota state.
type Writer struct {
	conn       *sql.DB
	keys       *keypool.Registry
	quotas     *quota.Registry
	budgets    *budget.Ledger
	interval   time.Duration
	limits     *ratelimit.Registry
	mu         sync.Mutex
	lastKeys   map[int64]keyRecord
	lastLimits map[int64]string
	lastQuota  map[int64]string
	lastBudget map[int64]budgetRecord
}

// NewWriter builds a runtime-state writer. The first flush persists every key.
func NewWriter(conn *sql.DB, keys *keypool.Registry, quotas *quota.Registry, budgets *budget.Ledger, interval time.Duration) *Writer {
	if interval <= 0 {
		interval = DefaultInterval
	}
	return &Writer{
		conn:       conn,
		keys:       keys,
		quotas:     quotas,
		budgets:    budgets,
		interval:   interval,
		lastKeys:   map[int64]keyRecord{},
		lastQuota:  map[int64]string{},
		lastBudget: map[int64]budgetRecord{},
		lastLimits: map[int64]string{},
	}
}

// PersistLimits adds the client rate-limit windows to every flush.
func (w *Writer) PersistLimits(limits *ratelimit.Registry) *Writer {
	w.limits = limits
	return w
}

// Run flushes at start, on every tick and once more when ctx is cancelled.
func (w *Writer) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	w.flush(ctx)
	for {
		select {
		case <-ctx.Done():
			flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			w.flush(flushCtx)
			return
		case <-ticker.C:
			w.flush(ctx)
		}
	}
}

func (w *Writer) flush(ctx context.Context) {
	if err := w.Flush(ctx); err != nil {
		slog.Warn("runtimepersist: flush failed", "error", err)
	}
}

// Flush persists only the rows that changed since the previous flush.
func (w *Writer) Flush(ctx context.Context) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	keyRecords := map[int64]keyRecord{}
	if w.keys != nil {
		for _, snapshot := range w.keys.Snapshots() {
			keyRecords[snapshot.Key.ID] = keyRecord{
				status:   string(snapshot.Key.Status),
				cooldown: unixOrZero(snapshot.Key.CooldownUntil),
				lastUsed: unixOrZero(snapshot.LastUsedAt),
			}
		}
	}
	quotaRecords := map[int64]string{}
	if w.quotas != nil {
		for _, snapshot := range w.quotas.Snapshots() {
			raw, err := encodeQuota(snapshot.Snapshot)
			if err != nil {
				return err
			}
			quotaRecords[snapshot.KeyID] = raw
		}
	}
	budgetRecords := map[int64]budgetRecord{}
	if w.budgets != nil {
		for _, snapshot := range w.budgets.Snapshots() {
			budgetRecords[snapshot.KeyID] = budgetRecord{
				used:  snapshot.Used,
				start: unixOrZero(snapshot.WindowStart),
			}
		}
	}

	limitRecords := map[int64]string{}
	if w.limits != nil {
		for keyID, state := range w.limits.Snapshots() {
			raw, err := json.Marshal(state)
			if err != nil {
				return err
			}
			limitRecords[keyID] = string(raw)
		}
	}

	tx, err := w.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	keyStmt, err := tx.PrepareContext(ctx, `
		UPDATE provider_keys SET status = ?, cooldown_until = ?, last_used_at = ?
		WHERE id = ?
	`)
	if err != nil {
		return err
	}
	defer keyStmt.Close()
	for keyID, record := range keyRecords {
		if previous, ok := w.lastKeys[keyID]; ok && previous == record {
			continue
		}
		if _, err := keyStmt.ExecContext(ctx, record.status, nullableUnix(record.cooldown), nullableUnix(record.lastUsed), keyID); err != nil {
			return err
		}
	}

	quotaStmt, err := tx.PrepareContext(ctx, `UPDATE provider_keys SET quota_state_json = ? WHERE id = ?`)
	if err != nil {
		return err
	}
	defer quotaStmt.Close()
	for keyID, raw := range quotaRecords {
		if previous, ok := w.lastQuota[keyID]; ok && previous == raw {
			continue
		}
		if _, err := quotaStmt.ExecContext(ctx, raw, keyID); err != nil {
			return err
		}
	}

	budgetStmt, err := tx.PrepareContext(ctx, `UPDATE client_keys SET budget_used = ?, budget_window_start = ? WHERE id = ?`)
	if err != nil {
		return err
	}
	defer budgetStmt.Close()
	for keyID, record := range budgetRecords {
		if previous, ok := w.lastBudget[keyID]; ok && previous == record {
			continue
		}
		if _, err := budgetStmt.ExecContext(ctx, record.used, record.start, keyID); err != nil {
			return err
		}
	}
	limitStmt, err := tx.PrepareContext(ctx, `UPDATE client_keys SET limit_state_json = ? WHERE id = ?`)
	if err != nil {
		return err
	}
	defer limitStmt.Close()
	for keyID, raw := range limitRecords {
		if previous, ok := w.lastLimits[keyID]; ok && previous == raw {
			continue
		}
		if _, err := limitStmt.ExecContext(ctx, raw, keyID); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	for keyID, raw := range limitRecords {
		w.lastLimits[keyID] = raw
	}
	for keyID, record := range keyRecords {
		w.lastKeys[keyID] = record
	}
	for keyID, raw := range quotaRecords {
		w.lastQuota[keyID] = raw
	}
	for keyID, record := range budgetRecords {
		w.lastBudget[keyID] = record
	}
	return nil
}

func encodeQuota(snapshot quota.Snapshot) (string, error) {
	record := quotaRecord{
		Requests:          snapshot.RequestsInWindow,
		Tokens:            snapshot.TokensInWindow,
		WindowResetsAt:    unixOrZero(snapshot.WindowResetsAt),
		RemainingRequests: snapshot.Upstream.RemainingRequests,
		RemainingTokens:   snapshot.Upstream.RemainingTokens,
		LimitRequests:     snapshot.Upstream.LimitRequests,
		LimitTokens:       snapshot.Upstream.LimitTokens,
		ResetsAt:          unixOrZero(snapshot.Upstream.ResetsAt),
		Balance:           snapshot.Upstream.Balance,
		Currency:          snapshot.Upstream.Currency,
		ObservedAt:        unixOrZero(snapshot.Upstream.At),
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func unixOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func nullableUnix(value int64) any {
	if value == 0 {
		return nil
	}
	return value
}
