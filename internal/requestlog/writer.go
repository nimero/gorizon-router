// Package requestlog writes request logs asynchronously in batches, so an
// HTTP response never waits for SQLite.
package requestlog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"modernc.org/sqlite"
)

// Event is one finished request as the admin UI sees it.
type Event struct {
	ID               int64
	RequestID        string
	CreatedAt        time.Time
	ClientKeyID      int64
	ClientKeyName    string
	ClientIP         string
	ProviderID       int64
	ProviderName     string
	ProviderKeyID    int64
	ProviderKeyName  string
	SubProvider      string
	ModelRequested   string
	ModelUsed        string
	RouteReason      string
	Modality         string
	Stream           bool
	StatusCode       int
	CacheHit         bool
	TTFTms           int64
	DurationMs       int64
	PromptTokens     int64
	CompletionTokens int64
	SavedTokens      int64
	Cost             float64
	SavedCost        float64
	ProxyUsed        string
	ErrorMessage     string
}

// Writer buffers events and inserts them in batches.
type Writer struct {
	conn      *sql.DB
	queue     chan Event
	batchSize int
	interval  time.Duration
	dropped   atomic.Int64
}

// NewWriter builds a writer. A non-positive interval defaults to one second.
func NewWriter(conn *sql.DB, queue, batchSize int, interval time.Duration) *Writer {
	if queue <= 0 {
		queue = 1024
	}
	if batchSize <= 0 {
		batchSize = 64
	}
	if interval <= 0 {
		interval = time.Second
	}
	return &Writer{conn: conn, queue: make(chan Event, queue), batchSize: batchSize, interval: interval}
}

// Enqueue never blocks: a full queue drops the event and counts the drop.
func (w *Writer) Enqueue(e Event) bool {
	select {
	case w.queue <- e:
		return true
	default:
		w.dropped.Add(1)
		return false
	}
}

// Dropped reports how many events were lost to a full queue.
func (w *Writer) Dropped() int64 { return w.dropped.Load() }

// Run flushes on the batch size and on the ticker, and drains the queue when
// the context is cancelled. Shutdown does not lose buffered events.
func (w *Writer) Run(ctx context.Context) {
	batch := make([]Event, 0, w.batchSize)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		w.insertWithRetry(ctx, batch)
		batch = batch[:0]
	}

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			for {
				select {
				case e := <-w.queue:
					batch = append(batch, e)
					if len(batch) >= w.batchSize {
						flush()
					}
				default:
					flush()
					return
				}
			}
		case e := <-w.queue:
			batch = append(batch, e)
			if len(batch) >= w.batchSize {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

// insertWithRetry retries only transient SQLite errors. A permanent error is
// split immediately, without pauses, until the events that cannot be written
// are counted in Dropped. Retry pauses yield to a shutdown context.
func (w *Writer) insertWithRetry(ctx context.Context, batch []Event) {
	lastErr := w.insertBatch(batch)
	if lastErr == nil {
		return
	}
	if !transientError(lastErr) {
		w.splitBatch(ctx, batch, lastErr)
		return
	}
	for attempt := 1; attempt < 3; attempt++ {
		timer := time.NewTimer(time.Duration(attempt) * 100 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			if err := w.insertBatch(batch); err == nil {
				return
			}
			w.splitBatch(ctx, batch, lastErr)
			return
		case <-timer.C:
		}
		lastErr = w.insertBatch(batch)
		if lastErr == nil {
			return
		}
		if !transientError(lastErr) {
			w.splitBatch(ctx, batch, lastErr)
			return
		}
	}
	w.splitBatch(ctx, batch, lastErr)
}

func (w *Writer) splitBatch(ctx context.Context, batch []Event, lastErr error) {
	if len(batch) > 1 {
		mid := len(batch) / 2
		w.insertWithRetry(ctx, batch[:mid])
		w.insertWithRetry(ctx, batch[mid:])
		return
	}
	slog.Error("requestlog: dropping an event that cannot be written", "error", lastErr)
	w.dropped.Add(1)
}

func (w *Writer) insertBatch(batch []Event) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return w.insert(ctx, batch)
}

// transientError reports a SQLite busy or locked condition. Everything else
// is permanent for this batch.
func transientError(err error) bool {
	var sqliteErr *sqlite.Error
	if !errors.As(err, &sqliteErr) {
		return false
	}
	switch sqliteErr.Code() & 0xff {
	case 5, 6: // SQLITE_BUSY, SQLITE_LOCKED
		return true
	default:
		return false
	}
}

func (w *Writer) insert(ctx context.Context, batch []Event) error {
	tx, err := w.conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO request_logs (
			request_id, created_at, client_key_id, client_key_name, client_ip, provider_id, provider_key_id,
			provider_key_name, sub_provider, model_requested, model_used, route_reason, modality, is_stream, status_code,
			is_cache_hit, ttft_ms, duration_ms, prompt_tokens, completion_tokens,
			saved_tokens, cost_in_base_currency, saved_cost, proxy_used, error_message
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return fmt.Errorf("prepare: %w", err)
	}
	defer stmt.Close()

	for _, e := range batch {
		if _, err := stmt.ExecContext(ctx,
			nullString(e.RequestID), e.CreatedAt.Unix(), nullableID(e.ClientKeyID), nullString(e.ClientKeyName), nullString(e.ClientIP),
			nullableID(e.ProviderID), nullableID(e.ProviderKeyID), nullString(e.ProviderKeyName),
			nullString(e.SubProvider), e.ModelRequested, e.ModelUsed, nullString(e.RouteReason), e.Modality, boolInt(e.Stream), e.StatusCode,
			boolInt(e.CacheHit), e.TTFTms, e.DurationMs, e.PromptTokens, e.CompletionTokens, e.SavedTokens,
			e.Cost, e.SavedCost, nullString(e.ProxyUsed), nullString(e.ErrorMessage),
		); err != nil {
			return fmt.Errorf("insert: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

func nullableID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
