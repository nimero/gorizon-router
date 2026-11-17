package store

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"time"
)

// DashboardStats is the 24-hour traffic summary shown on the overview page.
type DashboardStats struct {
	Requests24h        int64
	CacheHits24h       int64
	RPM                int64
	Cost24h            float64
	SavedCost24h       float64
	AvgTTFTms          int64
	ActiveClientKeys   int64
	ActiveProviderKeys int64
}

// LoadDashboardStats aggregates the retained request logs. Logs older than the
// 7-day retention window never reach this query.
func LoadDashboardStats(ctx context.Context, conn *sql.DB, now time.Time) (DashboardStats, error) {
	var stats DashboardStats
	dayCutoff := now.Add(-24 * time.Hour).Unix()
	minuteCutoff := now.Add(-time.Minute).Unix()
	var avgTTFT sql.NullFloat64

	err := conn.QueryRowContext(ctx, `
		SELECT COUNT(*),
		       COALESCE(SUM(CASE WHEN is_cache_hit = 1 THEN 1 ELSE 0 END), 0),
		       COALESCE(SUM(cost_in_base_currency), 0),
		       COALESCE(SUM(saved_cost), 0),
		       AVG(CASE WHEN ttft_ms > 0 THEN ttft_ms END),
		       COALESCE(SUM(CASE WHEN created_at >= ? THEN 1 ELSE 0 END), 0)
		FROM request_logs
		WHERE created_at >= ?
	`, minuteCutoff, dayCutoff).Scan(
		&stats.Requests24h, &stats.CacheHits24h, &stats.Cost24h,
		&stats.SavedCost24h, &avgTTFT, &stats.RPM,
	)
	if err != nil {
		return DashboardStats{}, fmt.Errorf("store: dashboard logs: %w", err)
	}
	if avgTTFT.Valid {
		stats.AvgTTFTms = int64(math.Round(avgTTFT.Float64))
	}
	if err := conn.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM client_keys WHERE is_active = 1`).Scan(&stats.ActiveClientKeys); err != nil {
		return DashboardStats{}, fmt.Errorf("store: dashboard client keys: %w", err)
	}
	if err := conn.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM provider_keys WHERE status = 'active'`).Scan(&stats.ActiveProviderKeys); err != nil {
		return DashboardStats{}, fmt.Errorf("store: dashboard provider keys: %w", err)
	}
	return stats, nil
}
