package store

import (
	"context"
	"database/sql"
	"fmt"

	"gorizon-router/internal/proxy"
)

// LoadProxyState reads the proxy topology: every proxy joined with its
// pool's strategy. Health is not stored here; it lives in the proxy.State
// and is maintained by the health checker.
func LoadProxyState(ctx context.Context, conn *sql.DB) ([]proxy.Config, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT p.id, p.pool_id, p.url, p.protocol, pl.strategy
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
		)
		if err := rows.Scan(&c.ID, &c.PoolID, &c.URL, &protoStr, &c.Strategy); err != nil {
			return nil, fmt.Errorf("store: scan proxy: %w", err)
		}
		proto, err := proxy.ParseProtocol(protoStr)
		if err != nil {
			return nil, fmt.Errorf("store: proxy %d: %w", c.ID, err)
		}
		c.Protocol = proto
		configs = append(configs, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate proxies: %w", err)
	}
	return configs, nil
}
