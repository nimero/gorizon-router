package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"time"

	"gorizon-router/internal/domain"
)

// ProviderAdmin is one provider row with its keys and models for the admin UI.
type ProviderAdmin struct {
	ID                int64
	Name              string
	Type              string
	BaseURL           string
	PriceCurrency     string
	BalanceProbe      domain.BalanceProbe
	BalanceProbeJSON  string
	ProxyPoolID       *int64
	KillSwitch        bool
	KeyRotation       string
	AuthScheme        string
	APIProtocol       string
	SupportsResponses bool
	Priority          int
	BreakerState      string
	BreakerTrips      int
	BreakerRetryAfter int64
	BreakerReason     string
	BreakerFailures   int
	BreakerWindow     int64
	Compat            domain.CompatConfig
	AutoSyncModels    bool
	Enabled           bool
	ModelCount        int
	SyncModelCount    int
	ManualModelCount  int
	Keys              []ProviderKeyAdmin
	Models            []ModelAdmin
}

// ProviderKeyAdmin carries the safe display form of a key, never its secret.
type ProviderKeyAdmin struct {
	ID            int64
	Name          string
	KeyHint       string
	Weight        int
	Status        string
	CooldownUntil *time.Time
	StickyProxyID *int64
	LastUsedAt    *time.Time
	LastResult    string
	LastResultAt  *time.Time
	QuotaRequests int64
	QuotaTokens   int64
	QuotaWindow   int64
}

// ModelAdmin is one model row as configured.
type ModelAdmin struct {
	ID                int64
	ModelID           string
	Alias             string
	Modality          string
	Modalities        []domain.Modality
	InputPrice        float64
	OutputPrice       float64
	Currency          string
	EffectiveCurrency string
	ContextLength     int
	Enabled           bool
	Upstream          domain.UpstreamConfig
	UpstreamIO        UpstreamIO
	UpstreamMissing   bool
}

// ClientKeyAdmin is one client key without its hash.
type ClientKeyAdmin struct {
	ID            int64
	Name          string
	KeyPrefix     string
	AllowedModels []string
	AllowedIPs    []string
	RPMLimit      int64
	RPDLimit      int64
	TPMLimit      int64
	BudgetLimit   float64
	BudgetUsed    float64
	ResetPeriod   string
	CacheEnabled  bool
	Active        bool
	ExpiresAt     int64
}

// ProxyPoolAdmin is one pool with its proxies.
type ProxyPoolAdmin struct {
	ID               int64
	Name             string
	Strategy         string
	HealthCheckURL   string
	CheckIntervalSec int
	Proxies          []ProxyAdmin
}

// ProxyAdmin is one proxy row as configured.
type ProxyAdmin struct {
	ID            int64
	URL           string
	Protocol      string
	Username      string
	HasPassword   bool
	Alive         bool
	LatencyMs     int64
	LastCheckedAt *time.Time
	DownReason    string
}

// Setting is one settings row.
type Setting struct {
	Key   string
	Value string
}

// ListProviders returns every provider, enabled or not, with its keys and models.
func ListProviders(ctx context.Context, conn *sql.DB) ([]ProviderAdmin, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT id, name, type, base_url, price_currency, proxy_pool_id, kill_switch,
		       key_rotation_strategy, custom_headers_json, compat_json, balance_probe_json, api_protocol,
		       supports_responses, auto_sync_models, is_enabled, priority,
		       (SELECT COUNT(*) FROM models m WHERE m.provider_id = providers.id),
		       (SELECT COUNT(*) FROM models m WHERE m.provider_id = providers.id AND m.price_source = 'sync'),
		       (SELECT COUNT(*) FROM models m WHERE m.provider_id = providers.id AND m.price_source = 'manual')
		FROM providers
		ORDER BY name
	`)
	if err != nil {
		return nil, fmt.Errorf("store: query providers for admin: %w", err)
	}
	defer rows.Close()

	var providers []ProviderAdmin
	byID := map[int64]int{}
	for rows.Next() {
		var (
			p       ProviderAdmin
			poolID  sql.NullInt64
			headers sql.NullString
			compat  string
			probe   sql.NullString
			kill    int
			auto    int
			enabled int
		)
		if err := rows.Scan(&p.ID, &p.Name, &p.Type, &p.BaseURL, &p.PriceCurrency, &poolID, &kill,
			&p.KeyRotation, &headers, &compat, &probe, &p.APIProtocol, &p.SupportsResponses, &auto, &enabled, &p.Priority,
			&p.ModelCount, &p.SyncModelCount, &p.ManualModelCount); err != nil {
			return nil, fmt.Errorf("store: scan provider for admin: %w", err)
		}
		plainHeaders, err := decryptNullable(headers)
		if err != nil {
			return nil, fmt.Errorf("store: provider %d: %w", p.ID, err)
		}
		scheme, err := parseProviderAuthScheme(plainHeaders)
		if err != nil {
			return nil, fmt.Errorf("store: provider %d: %w", p.ID, err)
		}
		p.Compat, err = domain.ParseCompat(compat)
		if err != nil {
			return nil, fmt.Errorf("store: provider %d: %w", p.ID, err)
		}
		if probe.Valid && probe.String != "" {
			p.BalanceProbeJSON = probe.String
			parsed, err := domain.ParseBalanceProbe(probe.String)
			if err != nil {
				slog.Warn("store: ignoring invalid balance probe", "provider_id", p.ID, "error", err)
			} else {
				p.BalanceProbe = parsed
			}
		}
		p.AuthScheme = string(scheme)
		p.KillSwitch = kill == 1
		p.AutoSyncModels = auto == 1
		p.Enabled = enabled == 1
		if poolID.Valid {
			id := poolID.Int64
			p.ProxyPoolID = &id
		}
		byID[p.ID] = len(providers)
		providers = append(providers, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate providers for admin: %w", err)
	}

	if err := attachProviderKeys(ctx, conn, providers, byID); err != nil {
		return nil, err
	}
	if err := attachProviderModels(ctx, conn, providers, byID, loadCurrencyBase(ctx, conn)); err != nil {
		return nil, err
	}
	return providers, nil
}

func attachProviderKeys(ctx context.Context, conn *sql.DB, providers []ProviderAdmin, byID map[int64]int) error {
	rows, err := conn.QueryContext(ctx, `
		SELECT id, provider_id, name, api_key_or_token, weight, status,
		       cooldown_until, sticky_proxy_id, last_used_at, quota_config_json
		FROM provider_keys
		ORDER BY provider_id, id
	`)
	if err != nil {
		return fmt.Errorf("store: query provider keys for admin: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			k        ProviderKeyAdmin
			provider int64
			raw      string
			cooldown sql.NullInt64
			sticky   sql.NullInt64
			lastUsed sql.NullInt64
			quota    sql.NullString
		)
		if err := rows.Scan(&k.ID, &provider, &k.Name, &raw, &k.Weight, &k.Status,
			&cooldown, &sticky, &lastUsed, &quota); err != nil {
			return fmt.Errorf("store: scan provider key for admin: %w", err)
		}
		secret, err := openSecret(raw)
		if err != nil {
			return fmt.Errorf("store: provider key %d: %w", k.ID, err)
		}
		k.KeyHint = hintSecret(secret)
		if cooldown.Valid {
			at := time.Unix(cooldown.Int64, 0).UTC()
			k.CooldownUntil = &at
		}
		if sticky.Valid {
			id := sticky.Int64
			k.StickyProxyID = &id
		}
		if lastUsed.Valid {
			at := time.Unix(lastUsed.Int64, 0).UTC()
			k.LastUsedAt = &at
		}
		if quota.Valid {
			rule, err := parseQuotaRule(quota.String)
			if err != nil {
				slog.Warn("store: ignoring invalid provider key quota", "key_id", k.ID, "error", err)
			} else {
				k.QuotaRequests = rule.Requests
				k.QuotaTokens = rule.Tokens
				k.QuotaWindow = int64(rule.Window.Seconds())
			}
		}
		if i, ok := byID[provider]; ok {
			providers[i].Keys = append(providers[i].Keys, k)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: iterate provider keys for admin: %w", err)
	}
	return nil
}

func attachProviderModels(ctx context.Context, conn *sql.DB, providers []ProviderAdmin, byID map[int64]int, baseCurrency string) error {
	rows, err := conn.QueryContext(ctx, `
		SELECT id, provider_id, model_id, alias, modality, modalities_json, input_price,
		       output_price, currency, context_length, is_enabled, upstream_config_json,
		       upstream_io_json, upstream_missing
		FROM models
		ORDER BY provider_id, model_id
	`)
	if err != nil {
		return fmt.Errorf("store: query models for admin: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			m          ModelAdmin
			provider   int64
			alias      sql.NullString
			modsJSON   sql.NullString
			context    sql.NullInt64
			enabled    int
			upstreamJS sql.NullString
			ioJSON     sql.NullString
			missing    int
		)
		if err := rows.Scan(&m.ID, &provider, &m.ModelID, &alias, &m.Modality, &modsJSON,
			&m.InputPrice, &m.OutputPrice, &m.Currency, &context, &enabled, &upstreamJS, &ioJSON, &missing); err != nil {
			return fmt.Errorf("store: scan model for admin: %w", err)
		}
		m.Alias = alias.String
		m.ContextLength = int(context.Int64)
		m.Enabled = enabled == 1
		m.UpstreamMissing = missing == 1
		if ioJSON.Valid && ioJSON.String != "" {
			if err := json.Unmarshal([]byte(ioJSON.String), &m.UpstreamIO); err != nil {
				m.UpstreamIO = UpstreamIO{}
			}
		}
		m.Modalities = modelModalities(m.Modality, modsJSON)
		if i, ok := byID[provider]; ok {
			m.EffectiveCurrency = m.Currency
			if m.EffectiveCurrency == "" {
				m.EffectiveCurrency = providers[i].PriceCurrency
			}
			if m.EffectiveCurrency == "" {
				m.EffectiveCurrency = baseCurrency
			}
		}
		if upstreamJS.Valid && upstreamJS.String != "" {
			cfg, err := domain.ParseUpstreamConfig(upstreamJS.String)
			if err != nil {
				return fmt.Errorf("store: model %d: %w", m.ID, err)
			}
			m.Upstream = cfg
		}
		if i, ok := byID[provider]; ok {
			providers[i].Models = append(providers[i].Models, m)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: iterate models for admin: %w", err)
	}
	return nil
}

// ListClientKeys returns active and inactive client keys, without their hashes.
func ListClientKeys(ctx context.Context, conn *sql.DB) ([]ClientKeyAdmin, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT id, name, key_prefix, allowed_models_json, allowed_ips_json,
		       rpm_limit, rpd_limit, tpm_limit,
		       budget_limit, budget_used, reset_period, cache_enabled, is_active, COALESCE(expires_at, 0)
		FROM client_keys
		ORDER BY name
	`)
	if err != nil {
		return nil, fmt.Errorf("store: query client keys for admin: %w", err)
	}
	defer rows.Close()

	var keys []ClientKeyAdmin
	for rows.Next() {
		var (
			k         ClientKeyAdmin
			allowed   sql.NullString
			allowedIP sql.NullString
			cache     int
			active    int
		)
		if err := rows.Scan(&k.ID, &k.Name, &k.KeyPrefix, &allowed, &allowedIP, &k.RPMLimit,
			&k.RPDLimit, &k.TPMLimit, &k.BudgetLimit, &k.BudgetUsed, &k.ResetPeriod, &cache, &active, &k.ExpiresAt); err != nil {
			return nil, fmt.Errorf("store: scan client key for admin: %w", err)
		}
		if allowedIP.Valid && allowedIP.String != "" {
			if err := json.Unmarshal([]byte(allowedIP.String), &k.AllowedIPs); err != nil {
				return nil, fmt.Errorf("store: client key %d allowed ips: %w", k.ID, err)
			}
		}
		if allowed.Valid {
			models, err := parseAllowedModels(allowed.String)
			if err != nil {
				return nil, fmt.Errorf("store: client key %d: %w", k.ID, err)
			}
			k.AllowedModels = models
		}
		k.CacheEnabled = cache == 1
		k.Active = active == 1
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate client keys for admin: %w", err)
	}
	return keys, nil
}

func ListProxyPools(ctx context.Context, conn *sql.DB) ([]ProxyPoolAdmin, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT id, name, strategy, health_check_url, check_interval_sec
		FROM proxy_pools
		ORDER BY name
	`)
	if err != nil {
		return nil, fmt.Errorf("store: query proxy pools: %w", err)
	}
	defer rows.Close()

	var pools []ProxyPoolAdmin
	byID := map[int64]int{}
	for rows.Next() {
		var (
			p      ProxyPoolAdmin
			health sql.NullString
		)
		if err := rows.Scan(&p.ID, &p.Name, &p.Strategy, &health, &p.CheckIntervalSec); err != nil {
			return nil, fmt.Errorf("store: scan proxy pool: %w", err)
		}
		p.HealthCheckURL = health.String
		byID[p.ID] = len(pools)
		pools = append(pools, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate proxy pools: %w", err)
	}

	proxyRows, err := conn.QueryContext(ctx, `
		SELECT id, pool_id, url, protocol, is_alive, latency_ms, last_checked_at
		FROM proxies
		ORDER BY pool_id, id
	`)
	if err != nil {
		return nil, fmt.Errorf("store: query proxies: %w", err)
	}
	defer proxyRows.Close()

	for proxyRows.Next() {
		var (
			p         ProxyAdmin
			pool      int64
			alive     int
			latency   sql.NullInt64
			checkedAt sql.NullInt64
		)
		if err := proxyRows.Scan(&p.ID, &pool, &p.URL, &p.Protocol, &alive,
			&latency, &checkedAt); err != nil {
			return nil, fmt.Errorf("store: scan proxy: %w", err)
		}
		plainURL, err := openSecret(p.URL)
		if err != nil {
			return nil, fmt.Errorf("store: proxy %d: %w", p.ID, err)
		}
		p.URL = plainURL
		if parsed, err := url.Parse(plainURL); err == nil && parsed.User != nil {
			p.Username = parsed.User.Username()
			_, p.HasPassword = parsed.User.Password()
		}
		p.Alive = alive == 1
		if latency.Valid {
			p.LatencyMs = latency.Int64
		}
		if checkedAt.Valid {
			at := time.Unix(checkedAt.Int64, 0).UTC()
			p.LastCheckedAt = &at
		}
		if i, ok := byID[pool]; ok {
			pools[i].Proxies = append(pools[i].Proxies, p)
		}
	}
	if err := proxyRows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate proxies: %w", err)
	}
	return pools, nil
}

// ResetProviderKey clears cooldown or dead state for one key of a provider.
// It reports false when the key does not belong to that provider.
func ResetProviderKey(ctx context.Context, conn *sql.DB, providerID, keyID int64) (bool, error) {
	result, err := conn.ExecContext(ctx, `
		UPDATE provider_keys
		SET status = 'active', cooldown_until = NULL
		WHERE id = ? AND provider_id = ?
	`, keyID, providerID)
	if err != nil {
		return false, fmt.Errorf("store: reset provider key: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: reset provider key rows: %w", err)
	}
	return affected > 0, nil
}

// GetSetting returns one settings value. A missing row yields an empty string.
func GetSetting(ctx context.Context, conn *sql.DB, key string) (string, error) {
	var value string
	err := conn.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("store: get setting %q: %w", key, err)
	}
	return value, nil
}

// SetSetting upserts one settings row.
func SetSetting(ctx context.Context, conn *sql.DB, key, value string) error {
	_, err := conn.ExecContext(ctx, `
		INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`, key, value)
	if err != nil {
		return fmt.Errorf("store: set setting %q: %w", key, err)
	}
	return nil
}

// SetAdminPasswordAndEpoch writes both in one transaction, so sessions are never
// revoked while the old password stays.
func SetAdminPasswordAndEpoch(ctx context.Context, conn *sql.DB, hash, epoch string) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin admin credentials: %w", err)
	}
	defer tx.Rollback()
	for _, row := range [][2]string{
		{"admin_password_hash", hash},
		{"admin_session_epoch", epoch},
	} {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO settings (key, value) VALUES (?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value
		`, row[0], row[1]); err != nil {
			return fmt.Errorf("store: save admin credentials: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit admin credentials: %w", err)
	}
	return nil
}

// CreateSetting inserts a new settings row and fails on a duplicate key.
func CreateSetting(ctx context.Context, conn *sql.DB, key, value string) error {
	_, err := conn.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)`, key, value)
	if err != nil {
		return fmt.Errorf("store: create setting %q: %w", key, err)
	}
	return nil
}

// ReservedSetting reports a key that a dedicated endpoint owns. Listing such a
// row would offer an edit that the settings API refuses.
func ReservedSetting(key string) bool {
	switch key {
	case "admin_password_hash", "admin_jwt_secret", "admin_session_epoch", AdminTOTPSetting:
		return true
	}
	return false
}

// ListSettings returns the settings an admin may see, sorted by key.
func ListSettings(ctx context.Context, conn *sql.DB) ([]Setting, error) {
	rows, err := conn.QueryContext(ctx, `SELECT key, value FROM settings ORDER BY key`)
	if err != nil {
		return nil, fmt.Errorf("store: query settings: %w", err)
	}
	defer rows.Close()

	var settings []Setting
	for rows.Next() {
		var s Setting
		if err := rows.Scan(&s.Key, &s.Value); err != nil {
			return nil, fmt.Errorf("store: scan setting: %w", err)
		}
		if ReservedSetting(s.Key) {
			continue
		}
		settings = append(settings, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate settings: %w", err)
	}
	return settings, nil
}

// hintSecret keeps enough of a credential for an admin to recognize it. A
// secret shorter than 16 bytes reveals too much of itself through its tail.
func hintSecret(raw string) string {
	if raw == "" {
		return ""
	}
	if len(raw) < 16 {
		return "[set]"
	}
	return "..." + raw[len(raw)-4:]
}
