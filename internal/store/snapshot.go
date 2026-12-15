// Package store is the only bridge between SQLite and the cache snapshot.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"gorizon-router/internal/cache"
	"gorizon-router/internal/domain"
)

// HotConfig is the hot state shared by the cache, key pools and quotas.
type HotConfig struct {
	Models       []domain.Model
	ClientKeys   []domain.ClientKey
	ProviderKeys []domain.ProviderKey
	Providers    []domain.Provider
	Combos       []domain.Combo
	Skipped      int
}

// queryer is implemented by both *sql.DB and *sql.Tx.
type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// LoadHotConfig reads all hot-path configuration in one read-only transaction,
// so every loader sees the same database snapshot.
func LoadHotConfig(ctx context.Context, conn *sql.DB) (HotConfig, error) {
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return HotConfig{}, fmt.Errorf("store: begin config snapshot: %w", err)
	}
	defer tx.Rollback()

	var cfg HotConfig
	var skipped int
	if cfg.Models, skipped, err = loadModels(ctx, tx); err != nil {
		return HotConfig{}, err
	}
	cfg.Skipped += skipped
	if cfg.ProviderKeys, skipped, err = loadProviderKeys(ctx, tx); err != nil {
		return HotConfig{}, err
	}
	cfg.Skipped += skipped
	if cfg.ClientKeys, skipped, err = loadClientKeys(ctx, tx); err != nil {
		return HotConfig{}, err
	}
	cfg.Skipped += skipped
	if cfg.Providers, skipped, err = loadProviders(ctx, tx); err != nil {
		return HotConfig{}, err
	}
	cfg.Skipped += skipped
	if cfg.Combos, err = loadCombos(ctx, tx); err != nil {
		return HotConfig{}, err
	}
	applyEffectiveCurrency(cfg.Models, cfg.Providers, loadCurrencyBase(ctx, tx))
	if err := tx.Commit(); err != nil {
		return HotConfig{}, fmt.Errorf("store: commit config snapshot: %w", err)
	}
	return cfg, nil
}

// LoadSnapshot reads models, provider keys, providers and active client keys into a snapshot.
func LoadSnapshot(ctx context.Context, conn *sql.DB) (*cache.Snapshot, error) {
	cfg, err := LoadHotConfig(ctx, conn)
	if err != nil {
		return nil, err
	}
	return cache.NewSnapshot(cfg.Models, cfg.ClientKeys, cfg.ProviderKeys, cfg.Providers, cfg.Combos), nil
}

func loadProviders(ctx context.Context, conn queryer) ([]domain.Provider, int, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT id, name, type, base_url, price_currency, proxy_pool_id, key_rotation_strategy,
		       custom_headers_json, compat_json, balance_probe_json, api_protocol, supports_responses, priority
		FROM providers
		WHERE is_enabled = 1
	`)
	if err != nil {
		return nil, 0, fmt.Errorf("store: query providers: %w", err)
	}
	defer rows.Close()

	var providers []domain.Provider
	skipped := 0
	for rows.Next() {
		var (
			p         domain.Provider
			poolID    sql.NullInt64
			rotation  string
			headers   sql.NullString
			compat    string
			probe     sql.NullString
			protocol  string
			responses int
		)
		if err := rows.Scan(&p.ID, &p.Name, &p.Type, &p.BaseURL, &p.PriceCurrency, &poolID, &rotation, &headers, &compat, &probe, &protocol, &responses, &p.Priority); err != nil {
			return nil, 0, fmt.Errorf("store: scan provider: %w", err)
		}
		strategy, err := domain.ParseRotationStrategy(rotation)
		if err != nil {
			slog.Warn("store: skipping provider with an invalid rotation", "provider_id", p.ID, "error", err)
			skipped++
			continue
		}
		p.KeyRotation = strategy
		if poolID.Valid {
			id := poolID.Int64
			p.ProxyPoolID = &id
		}
		if headers.Valid {
			plain, err := decryptNullable(headers)
			if err != nil {
				slog.Warn("store: skipping provider with unreadable headers", "provider_id", p.ID, "error", err)
				skipped++
				continue
			}
			scheme, err := parseProviderAuthScheme(plain)
			if err != nil {
				slog.Warn("store: skipping provider with an invalid auth scheme", "provider_id", p.ID, "error", err)
				skipped++
				continue
			}
			p.AuthScheme = scheme
		}
		p.Compat, err = domain.ParseCompat(compat)
		if err != nil {
			slog.Warn("store: skipping provider with invalid compat", "provider_id", p.ID, "error", err)
			skipped++
			continue
		}
		if probe.Valid && probe.String != "" {
			balanceProbe, err := domain.ParseBalanceProbe(probe.String)
			if err == nil {
				err = balanceProbe.Validate(p.BaseURL)
			}
			if err != nil {
				// A broken probe loses only the balance read. Dropping the
				// provider would take its models and routing out of service.
				slog.Warn("store: ignoring invalid balance probe", "provider_id", p.ID, "error", err)
			} else {
				p.BalanceProbe = balanceProbe
			}
		}
		p.APIProtocol, err = domain.ParseAPIProtocol(protocol)
		if err != nil {
			slog.Warn("store: skipping provider with an invalid api protocol", "provider_id", p.ID, "error", err)
			skipped++
			continue
		}
		p.SupportsResponses = responses == 1
		providers = append(providers, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("store: iterate providers: %w", err)
	}
	return providers, skipped, nil
}

func loadModels(ctx context.Context, conn queryer) ([]domain.Model, int, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT m.id, m.provider_id, m.model_id, m.alias, m.modality, m.modalities_json,
		       m.input_price, m.output_price, m.currency, m.context_length, m.upstream_config_json
		FROM models m
		JOIN providers p ON p.id = m.provider_id
		WHERE m.is_enabled = 1 AND p.is_enabled = 1
	`)
	if err != nil {
		return nil, 0, fmt.Errorf("store: query models: %w", err)
	}
	defer rows.Close()

	var models []domain.Model
	skipped := 0
	for rows.Next() {
		var (
			m          domain.Model
			alias      sql.NullString
			modStr     string
			modsJSON   sql.NullString
			context    sql.NullInt64
			upstreamJS sql.NullString
		)
		if err := rows.Scan(&m.ID, &m.ProviderID, &m.ModelID, &alias, &modStr, &modsJSON,
			&m.InputPrice, &m.OutputPrice, &m.Currency, &context, &upstreamJS); err != nil {
			return nil, 0, fmt.Errorf("store: scan model: %w", err)
		}
		modality, err := domain.ParseModality(modStr)
		if err != nil {
			slog.Warn("store: skipping model with an invalid modality", "model_id", m.ID, "error", err)
			skipped++
			continue
		}
		m.Modality = modality
		m.Modalities = modelModalities(modStr, modsJSON)
		m.Alias = alias.String
		m.ContextLength = int(context.Int64)
		if upstreamJS.Valid && upstreamJS.String != "" {
			cfg, err := domain.ParseUpstreamConfig(upstreamJS.String)
			if err != nil {
				slog.Warn("store: skipping model with invalid upstream config", "model_id", m.ID, "error", err)
				skipped++
				continue
			}
			m.Upstream = cfg
		}
		models = append(models, m)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("store: iterate models: %w", err)
	}
	return models, skipped, nil
}

func loadProviderKeys(ctx context.Context, conn queryer) ([]domain.ProviderKey, int, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT id, provider_id, name, api_key_or_token, weight, status, cooldown_until, sticky_proxy_id, quota_config_json, last_used_at
		FROM provider_keys
	`)
	if err != nil {
		return nil, 0, fmt.Errorf("store: query provider keys: %w", err)
	}
	defer rows.Close()

	var keys []domain.ProviderKey
	skipped := 0
	for rows.Next() {
		var (
			k             domain.ProviderKey
			apiKey        string
			statusStr     string
			cooldownUntil sql.NullInt64
			stickyProxy   sql.NullInt64
			quotaJSON     sql.NullString
			lastUsed      sql.NullInt64
		)
		if err := rows.Scan(&k.ID, &k.ProviderID, &k.Name, &apiKey, &k.Weight, &statusStr,
			&cooldownUntil, &stickyProxy, &quotaJSON, &lastUsed); err != nil {
			return nil, 0, fmt.Errorf("store: scan provider key: %w", err)
		}
		status, err := domain.ParseKeyStatus(statusStr)
		if err != nil {
			slog.Warn("store: skipping provider key with an invalid status", "key_id", k.ID, "error", err)
			skipped++
			continue
		}
		k.Status = status
		secret, err := openSecret(apiKey)
		if err != nil {
			slog.Warn("store: skipping provider key that cannot be decrypted", "key_id", k.ID, "error", err)
			skipped++
			continue
		}
		k.APIKey = domain.Secret(secret)
		if quotaJSON.Valid {
			rule, err := parseQuotaRule(quotaJSON.String)
			if err != nil {
				slog.Warn("store: ignoring invalid provider key quota", "key_id", k.ID, "error", err)
			} else {
				k.Quota = rule
			}
		}
		if cooldownUntil.Valid {
			k.CooldownUntil = time.Unix(cooldownUntil.Int64, 0).UTC()
		}
		if stickyProxy.Valid {
			id := stickyProxy.Int64
			k.StickyProxyID = &id
		}
		if lastUsed.Valid {
			k.LastUsedAt = time.Unix(lastUsed.Int64, 0).UTC()
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("store: iterate provider keys: %w", err)
	}
	return keys, skipped, nil
}

func loadClientKeys(ctx context.Context, conn queryer) ([]domain.ClientKey, int, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT id, name, key_hash, key_prefix, allowed_models_json, allowed_ips_json,
		       rpm_limit, rpd_limit, tpm_limit, budget_limit, budget_used, budget_window_start, reset_period,
		       cache_enabled, compression_config_json, expires_at
		FROM client_keys
		WHERE is_active = 1
	`)
	if err != nil {
		return nil, 0, fmt.Errorf("store: query client keys: %w", err)
	}
	defer rows.Close()

	var keys []domain.ClientKey
	skipped := 0
	for rows.Next() {
		var (
			k               domain.ClientKey
			allowedJSON     sql.NullString
			allowedIPsJSON  sql.NullString
			budgetWindow    int64
			resetPeriod     string
			cacheEnabled    int
			compressionJSON sql.NullString
			expiresAt       sql.NullInt64
		)
		if err := rows.Scan(&k.ID, &k.Name, &k.KeyHash, &k.KeyPrefix, &allowedJSON, &allowedIPsJSON,
			&k.RPMLimit, &k.RPDLimit, &k.TPMLimit, &k.BudgetLimit, &k.BudgetUsed, &budgetWindow, &resetPeriod,
			&cacheEnabled, &compressionJSON, &expiresAt); err != nil {
			return nil, 0, fmt.Errorf("store: scan client key: %w", err)
		}
		if expiresAt.Valid && expiresAt.Int64 > 0 {
			k.ExpiresAt = time.Unix(expiresAt.Int64, 0).UTC()
		}
		if budgetWindow > 0 {
			k.BudgetWindowStart = time.Unix(budgetWindow, 0).UTC()
		}
		period, err := domain.ParseResetPeriod(resetPeriod)
		if err != nil {
			slog.Warn("store: skipping client key with an invalid reset period", "key_id", k.ID, "error", err)
			skipped++
			continue
		}
		k.ResetPeriod = period
		if allowedJSON.Valid {
			allowed, err := parseAllowedModels(allowedJSON.String)
			if err != nil {
				slog.Warn("store: skipping client key with invalid allowed models", "key_id", k.ID, "error", err)
				skipped++
				continue
			}
			k.AllowedModels = allowed
		}
		if allowedIPsJSON.Valid && allowedIPsJSON.String != "" {
			var values []string
			if err := json.Unmarshal([]byte(allowedIPsJSON.String), &values); err != nil {
				slog.Warn("store: skipping client key with invalid allowed ips", "key_id", k.ID, "error", err)
				skipped++
				continue
			}
			acl, err := domain.ParseIPACL(values)
			if err != nil {
				slog.Warn("store: skipping client key with invalid allowed ips", "key_id", k.ID, "error", err)
				skipped++
				continue
			}
			k.AllowedIPs = acl
		}
		k.CacheEnabled = cacheEnabled == 1
		if compressionJSON.Valid {
			cfg, err := parseCompression(compressionJSON.String)
			if err != nil {
				slog.Warn("store: skipping client key with invalid compression", "key_id", k.ID, "error", err)
				skipped++
				continue
			}
			k.Compression = cfg
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("store: iterate client keys: %w", err)
	}
	return keys, skipped, nil
}

func parseAllowedModels(raw string) ([]string, error) {
	var models []string
	if err := json.Unmarshal([]byte(raw), &models); err != nil {
		return nil, fmt.Errorf("parse allowed_models_json: %w", err)
	}
	return models, nil
}

func decryptNullable(raw sql.NullString) (sql.NullString, error) {
	if !raw.Valid || raw.String == "" {
		return raw, nil
	}
	plain, err := openSecret(raw.String)
	if err != nil {
		return sql.NullString{}, err
	}
	return sql.NullString{String: plain, Valid: true}, nil
}
