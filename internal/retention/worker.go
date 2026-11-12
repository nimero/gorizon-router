package retention

import (
	"context"
	"database/sql"
	"log/slog"
	"time"
)

// DefaultInterval is the hourly cleanup cadence from the specification.
const DefaultInterval = time.Hour

// Worker runs Clean immediately and then on a ticker until its context is
// cancelled. It is the only writer of daily_stats and cache expiry, so it
// needs no extra coordination.
type Worker struct {
	conn     *sql.DB
	interval time.Duration
}

// NewWorker returns a cleanup worker. A non-positive interval falls back to
// DefaultInterval.
func NewWorker(conn *sql.DB, interval time.Duration) *Worker {
	if interval <= 0 {
		interval = DefaultInterval
	}
	return &Worker{conn: conn, interval: interval}
}

// Run blocks until ctx is cancelled. Every failure is reported and never
// stops the worker: a transient SQLITE_BUSY must not disable retention.
func (w *Worker) Run(ctx context.Context) {
	w.clean(ctx)

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.clean(ctx)
		}
	}
}

func (w *Worker) clean(ctx context.Context) {
	result, err := Clean(ctx, w.conn, time.Now())
	if err != nil {
		slog.Error("retention: cleanup failed", "error", err)
		return
	}
	if result.ArchivedLogs > 0 || result.CachePurged > 0 {
		slog.Debug("retention: cleaned",
			"archived_logs", result.ArchivedLogs,
			"purged_cache", result.CachePurged,
		)
	}
}
