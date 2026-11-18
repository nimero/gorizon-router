package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"gorizon-router/internal/proxy"
)

// ErrProxyInUseByStickyKey refuses to change a key's pinned egress proxy
// without an explicit force.
var ErrProxyInUseByStickyKey = errors.New("store: proxy is pinned by a provider key")

// ErrPoolInUseByStickyKey refuses to delete a pool that still holds a pinned
// proxy; every proxy in it would disappear and silently unbind the key.
var ErrPoolInUseByStickyKey = errors.New("store: proxy pool has a proxy pinned by a provider key")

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
// because of the ON DELETE SET NULL foreign key, except a kill-switch provider
// or a provider key with a pinned proxy, which must not silently lose their
// egress identity.
func DeleteProxyPool(ctx context.Context, conn *sql.DB, id int64) (bool, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("store: delete proxy pool: %w", err)
	}
	defer tx.Rollback()

	var guarded int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM providers WHERE proxy_pool_id = ? AND kill_switch = 1
	`, id).Scan(&guarded); err != nil {
		return false, fmt.Errorf("store: check proxy pool guard: %w", err)
	}
	if guarded > 0 {
		return false, ErrPoolInUseByKillSwitch
	}
	var pinned int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM provider_keys pk
		JOIN proxies p ON p.id = pk.sticky_proxy_id
		WHERE p.pool_id = ?
	`, id).Scan(&pinned); err != nil {
		return false, fmt.Errorf("store: check sticky pool guard: %w", err)
	}
	if pinned > 0 {
		return false, ErrPoolInUseByStickyKey
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM proxy_pools WHERE id = ?`, id)
	if err != nil {
		return false, fmt.Errorf("store: delete proxy pool: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: delete proxy pool rows: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("store: commit proxy pool delete: %w", err)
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
	secret, err := sealSecret(url)
	if err != nil {
		return 0, fmt.Errorf("store: encrypt proxy url: %w", err)
	}
	result, err := conn.ExecContext(ctx, `INSERT INTO proxies (pool_id, url, protocol) VALUES (?, ?, ?)`, poolID, secret, protocol)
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
		secret, err := sealSecret(url)
		if err != nil {
			return 0, nil, fmt.Errorf("store: encrypt proxy url: %w", err)
		}
		if _, err := stmt.ExecContext(ctx, poolID, secret, protocol); err != nil {
			return 0, nil, fmt.Errorf("store: import proxy: %w", err)
		}
		added++
	}
	if err := tx.Commit(); err != nil {
		return 0, nil, fmt.Errorf("store: commit proxy import: %w", err)
	}
	return added, invalid, nil
}

// UpdateProxy replaces the url and protocol of one proxy inside a pool. With
// keepPassword, a new URL without a password keeps the stored one, so the admin
// never has to retype a secret the API only shows as a flag.
func UpdateProxy(ctx context.Context, conn *sql.DB, poolID, id int64, rawURL string, keepPassword bool) (bool, error) {
	url, protocol, err := validateProxyURL(rawURL)
	if err != nil {
		return false, fmt.Errorf("store: update proxy: %w", err)
	}
	if keepPassword {
		url, err = mergeProxyPassword(ctx, conn, poolID, id, url)
		if err != nil {
			return false, err
		}
	}
	secret, err := sealSecret(url)
	if err != nil {
		return false, fmt.Errorf("store: encrypt proxy url: %w", err)
	}
	result, err := conn.ExecContext(ctx, `UPDATE proxies SET url = ?, protocol = ? WHERE id = ? AND pool_id = ?`, secret, protocol, id, poolID)
	if err != nil {
		return false, fmt.Errorf("store: update proxy: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: update proxy rows: %w", err)
	}
	return affected > 0, nil
}

func mergeProxyPassword(ctx context.Context, conn *sql.DB, poolID, id int64, newURL string) (string, error) {
	var stored string
	err := conn.QueryRowContext(ctx,
		`SELECT url FROM proxies WHERE id = ? AND pool_id = ?`, id, poolID).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return newURL, nil
	}
	if err != nil {
		return "", fmt.Errorf("store: read proxy for password merge: %w", err)
	}
	oldRaw, err := openSecret(stored)
	if err != nil {
		return "", fmt.Errorf("store: decrypt proxy for password merge: %w", err)
	}
	oldParsed, err := url.Parse(oldRaw)
	if err != nil || oldParsed.User == nil {
		return newURL, nil
	}
	oldPassword, hasOld := oldParsed.User.Password()
	if !hasOld {
		return newURL, nil
	}
	newParsed, err := url.Parse(newURL)
	if err != nil || newParsed.User == nil {
		return newURL, nil
	}
	if _, hasNew := newParsed.User.Password(); hasNew {
		return newURL, nil
	}
	newParsed.User = url.UserPassword(newParsed.User.Username(), oldPassword)
	return newParsed.String(), nil
}

// DeleteProxy removes one proxy from a pool. A key pinned to it blocks the
// delete unless force is set; force unbinds those keys in the same transaction.
func DeleteProxy(ctx context.Context, conn *sql.DB, poolID, id int64, force bool) (bool, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("store: delete proxy: %w", err)
	}
	defer tx.Rollback()

	var exists int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM proxies WHERE id = ? AND pool_id = ?`, id, poolID).Scan(&exists); err != nil {
		return false, fmt.Errorf("store: check proxy: %w", err)
	}
	if exists == 0 {
		return false, nil
	}
	if force {
		if _, err := tx.ExecContext(ctx, `UPDATE provider_keys SET sticky_proxy_id = NULL WHERE sticky_proxy_id = ?`, id); err != nil {
			return false, fmt.Errorf("store: unbind sticky proxy: %w", err)
		}
	} else {
		var pinned int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM provider_keys WHERE sticky_proxy_id = ?`, id).Scan(&pinned); err != nil {
			return false, fmt.Errorf("store: check sticky proxy guard: %w", err)
		}
		if pinned > 0 {
			return false, ErrProxyInUseByStickyKey
		}
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM proxies WHERE id = ? AND pool_id = ?`, id, poolID)
	if err != nil {
		return false, fmt.Errorf("store: delete proxy: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: delete proxy rows: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("store: commit proxy delete: %w", err)
	}
	return affected > 0, nil
}
