package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"gorizon-router/internal/proxy"
)

// LoadProxyState reads every proxy joined with its pool strategy. Health is not stored here.
func LoadProxyState(ctx context.Context, conn *sql.DB) ([]proxy.Config, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT p.id, p.pool_id, p.url, p.protocol, pl.strategy, COALESCE(pl.health_check_url, ''), pl.check_interval_sec
		FROM proxies p
		JOIN proxy_pools pl ON pl.id = p.pool_id
	`)
	if err != nil {
		return nil, fmt.Errorf("store: query proxies: %w", err)
	}
	defer rows.Close()

	var configs []proxy.Config
	for rows.Next() {
		var (
			c        proxy.Config
			protoStr string
			seconds  int64
		)
		if err := rows.Scan(&c.ID, &c.PoolID, &c.URL, &protoStr, &c.Strategy, &c.HealthCheckURL, &seconds); err != nil {
			return nil, fmt.Errorf("store: scan proxy: %w", err)
		}
		plain, err := openSecret(c.URL)
		if err != nil {
			return nil, fmt.Errorf("store: proxy %d: %w", c.ID, err)
		}
		c.URL = plain
		proto, err := proxy.ParseProtocol(protoStr)
		if err != nil {
			return nil, fmt.Errorf("store: proxy %d: %w", c.ID, err)
		}
		c.Protocol = proto
		c.CheckInterval = time.Duration(seconds) * time.Second
		configs = append(configs, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate proxies: %w", err)
	}
	return configs, nil
}
