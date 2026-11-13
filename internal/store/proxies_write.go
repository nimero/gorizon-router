package store

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strings"

	"gorizon-router/internal/proxy"
)

// ProxyPoolInput is one proxy pool from the drawer.
type ProxyPoolInput struct {
	Name             string
	Strategy         string
	HealthCheckURL   string
	CheckIntervalSec int
}

// prepareProxyPool trims the editable fields and turns a scheme-less health
// URL such as x.com into https://x.com, so the common shorthand saves.
func prepareProxyPool(in ProxyPoolInput) (ProxyPoolInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return in, fmt.Errorf("proxy pool name is required")
	}
	switch in.Strategy {
	case "round_robin", "random", "sticky":
	default:
		return in, fmt.Errorf("unknown proxy pool strategy %q", in.Strategy)
	}
	if in.CheckIntervalSec <= 0 {
		return in, fmt.Errorf("check interval must be positive")
	}
	raw := strings.TrimSpace(in.HealthCheckURL)
	if raw != "" && !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	if raw != "" {
		parsed, err := url.Parse(raw)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return in, fmt.Errorf("health check url must be absolute http or https")
		}
		in.HealthCheckURL = parsed.String()
	}
	return in, nil
}

// CreateProxyPool inserts one pool and returns its id.
func CreateProxyPool(ctx context.Context, conn *sql.DB, in ProxyPoolInput) (int64, error) {
	if in.CheckIntervalSec == 0 {
		in.CheckIntervalSec = 60
	}
	prepared, err := prepareProxyPool(in)
	if err != nil {
		return 0, fmt.Errorf("store: create proxy pool: %w", err)
	}
	in = prepared
	result, err := conn.ExecContext(ctx, `
		INSERT INTO proxy_pools (name, strategy, health_check_url, check_interval_sec)
		VALUES (?, ?, ?, ?)
	`, in.Name, in.Strategy, nullString(in.HealthCheckURL), in.CheckIntervalSec)
	if err != nil {
		return 0, fmt.Errorf("store: insert proxy pool: %w", err)
	}
	return result.LastInsertId()
}

// UpdateProxyPool replaces one pool.
func UpdateProxyPool(ctx context.Context, conn *sql.DB, id int64, in ProxyPoolInput) (bool, error) {
	if in.CheckIntervalSec == 0 {
		in.CheckIntervalSec = 60
	}
	prepared, err := prepareProxyPool(in)
	if err != nil {
		return false, fmt.Errorf("store: update proxy pool: %w", err)
	}
	in = prepared
	result, err := conn.ExecContext(ctx, `
		UPDATE proxy_pools SET name = ?, strategy = ?, health_check_url = ?, check_interval_sec = ?
		WHERE id = ?
	`, in.Name, in.Strategy, nullString(in.HealthCheckURL), in.CheckIntervalSec, id)
	if err != nil {
		return false, fmt.Errorf("store: update proxy pool: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: update proxy pool rows: %w", err)
	}
	return affected > 0, nil
}

// DeleteProxyPool removes a pool. Providers assigned to it fall back to direct
// because of the ON DELETE SET NULL foreign key, except a kill-switch provider,
// which must not silently lose its strict IP lock.
func DeleteProxyPool(ctx context.Context, conn *sql.DB, id int64) (bool, error) {
	var guarded int
	if err := conn.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM providers WHERE proxy_pool_id = ? AND kill_switch = 1
	`, id).Scan(&guarded); err != nil {
		return false, fmt.Errorf("store: check proxy pool guard: %w", err)
	}
	if guarded > 0 {
		return false, ErrPoolInUseByKillSwitch
	}
	result, err := conn.ExecContext(ctx, `DELETE FROM proxy_pools WHERE id = ?`, id)
	if err != nil {
		return false, fmt.Errorf("store: delete proxy pool: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: delete proxy pool rows: %w", err)
	}
	return affected > 0, nil
}

func validateProxyURL(raw string) (string, string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" {
		return "", "", fmt.Errorf("proxy url must look like protocol://user:pass@host:port")
	}
	protocol, err := proxy.ParseProtocol(parsed.Scheme)
	if err != nil {
		return "", "", err
	}
	return parsed.String(), string(protocol), nil
}

// AddProxy inserts one proxy into a pool.
func AddProxy(ctx context.Context, conn *sql.DB, poolID int64, rawURL string) (int64, error) {
	url, protocol, err := validateProxyURL(rawURL)
	if err != nil {
		return 0, fmt.Errorf("store: add proxy: %w", err)
	}
	result, err := conn.ExecContext(ctx, `INSERT INTO proxies (pool_id, url, protocol) VALUES (?, ?, ?)`, poolID, url, protocol)
	if err != nil {
		return 0, fmt.Errorf("store: insert proxy: %w", err)
	}
	return result.LastInsertId()
}

// ImportProxies inserts every valid line and reports the invalid ones.
func ImportProxies(ctx context.Context, conn *sql.DB, poolID int64, lines []string) (int, []string, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, nil, fmt.Errorf("store: import proxies: %w", err)
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO proxies (pool_id, url, protocol) VALUES (?, ?, ?)`)
	if err != nil {
		return 0, nil, fmt.Errorf("store: prepare proxy import: %w", err)
	}
	defer stmt.Close()

	added := 0
	var invalid []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		url, protocol, err := validateProxyURL(line)
		if err != nil {
			invalid = append(invalid, line)
			continue
		}
		if _, err := stmt.ExecContext(ctx, poolID, url, protocol); err != nil {
			return 0, nil, fmt.Errorf("store: import proxy: %w", err)
		}
		added++
	}
	if err := tx.Commit(); err != nil {
		return 0, nil, fmt.Errorf("store: commit proxy import: %w", err)
	}
	return added, invalid, nil
}

// UpdateProxy replaces the url and protocol of one proxy inside a pool.
func UpdateProxy(ctx context.Context, conn *sql.DB, poolID, id int64, rawURL string) (bool, error) {
	url, protocol, err := validateProxyURL(rawURL)
	if err != nil {
		return false, fmt.Errorf("store: update proxy: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE proxies SET url = ?, protocol = ? WHERE id = ? AND pool_id = ?`, url, protocol, id, poolID)
	if err != nil {
		return false, fmt.Errorf("store: update proxy: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: update proxy rows: %w", err)
	}
	return affected > 0, nil
}

// DeleteProxy removes one proxy from a pool.
func DeleteProxy(ctx context.Context, conn *sql.DB, poolID, id int64) (bool, error) {
	result, err := conn.ExecContext(ctx, `DELETE FROM proxies WHERE id = ? AND pool_id = ?`, id, poolID)
	if err != nil {
		return false, fmt.Errorf("store: delete proxy: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: delete proxy rows: %w", err)
	}
	return affected > 0, nil
}
