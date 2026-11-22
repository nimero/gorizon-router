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
}

// LoadHotConfig reads all hot-path configuration in one pass.
func LoadHotConfig(ctx context.Context, conn *sql.DB) (HotConfig, error) {
	var cfg HotConfig
	var err error
	if cfg.Models, err = loadModels(ctx, conn); err != nil {
		return HotConfig{}, err
	}
	if cfg.ProviderKeys, err = loadProviderKeys(ctx, conn); err != nil {
		return HotConfig{}, err
	}
	if cfg.ClientKeys, err = loadClientKeys(ctx, conn); err != nil {
		return HotConfig{}, err
	}
	if cfg.Providers, err = loadProviders(ctx, conn); err != nil {
		return HotConfig{}, err
	}
	if cfg.Combos, err = loadCombos(ctx, conn); err != nil {
		return HotConfig{}, err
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

func loadProviders(ctx context.Context, conn *sql.DB) ([]domain.Provider, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT id, name, type, base_url, proxy_pool_id, key_rotation_strategy,
		       custom_headers_json, compat_json
		FROM providers
		WHERE is_enabled = 1
	`)
	if err != nil {
		return nil, fmt.Errorf("store: query providers: %w", err)
	}
	defer rows.Close()

	var providers []domain.Provider
	for rows.Next() {
		var (
			p        domain.Provider
			poolID   sql.NullInt64
			rotation string
			headers  sql.NullString
			compat   string
		)
		if err := rows.Scan(&p.ID, &p.Name, &p.Type, &p.BaseURL, &poolID, &rotation, &headers, &compat); err != nil {
			return nil, fmt.Errorf("store: scan provider: %w", err)
		}
		strategy, err := domain.ParseRotationStrategy(rotation)
		if err != nil {
			return nil, fmt.Errorf("store: provider %d: %w", p.ID, err)
		}
		p.KeyRotation = strategy
		if poolID.Valid {
			id := poolID.Int64
			p.ProxyPoolID = &id
		}
		if headers.Valid {
			plain, err := decryptNullable(headers)
			if err != nil {
				return nil, fmt.Errorf("store: provider %d: %w", p.ID, err)
			}
			scheme, err := parseProviderAuthScheme(plain)
			if err != nil {
				return nil, fmt.Errorf("store: provider %d: %w", p.ID, err)
			}
			p.AuthScheme = scheme
		}
		p.Compat, err = domain.ParseCompat(compat)
		if err != nil {
			return nil, fmt.Errorf("store: provider %d: %w", p.ID, err)
		}
		providers = append(providers, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate providers: %w", err)
	}
	return providers, nil
}

func loadModels(ctx context.Context, conn *sql.DB) ([]domain.Model, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT m.id, m.provider_id, m.model_id, m.alias, m.modality, m.modalities_json,
		       m.input_price, m.output_price, m.currency, m.context_length, m.upstream_config_json
		FROM models m
		JOIN providers p ON p.id = m.provider_id
		WHERE m.is_enabled = 1 AND p.is_enabled = 1
	`)
	if err != nil {
		return nil, fmt.Errorf("store: query models: %w", err)
	}
	defer rows.Close()

	var models []domain.Model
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
			return nil, fmt.Errorf("store: scan model: %w", err)
		}
		modality, err := domain.ParseModality(modStr)
		if err != nil {
			return nil, fmt.Errorf("store: model %d: %w", m.ID, err)
		}
		m.Modality = modality
		m.Modalities = modelModalities(modStr, modsJSON)
		m.Alias = alias.String
		m.ContextLength = int(context.Int64)
		if upstreamJS.Valid && upstreamJS.String != "" {
			cfg, err := domain.ParseUpstreamConfig(upstreamJS.String)
			if err != nil {
				return nil, fmt.Errorf("store: model %d: %w", m.ID, err)
			}
			m.Upstream = cfg
		}
		models = append(models, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate models: %w", err)
	}
	return models, nil
}

func loadProviderKeys(ctx context.Context, conn *sql.DB) ([]domain.ProviderKey, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT id, provider_id, name, api_key_or_token, weight, status, cooldown_until, sticky_proxy_id, quota_config_json, last_used_at
		FROM provider_keys
	`)
	if err != nil {
		return nil, fmt.Errorf("store: query provider keys: %w", err)
	}
	defer rows.Close()

	var keys []domain.ProviderKey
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
			return nil, fmt.Errorf("store: scan provider key: %w", err)
		}
		status, err := domain.ParseKeyStatus(statusStr)
		if err != nil {
			return nil, fmt.Errorf("store: provider key %d: %w", k.ID, err)
		}
		k.Status = status
		secret, err := openSecret(apiKey)
		if err != nil {
			return nil, fmt.Errorf("store: provider key %d: %w", k.ID, err)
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
		return nil, fmt.Errorf("store: iterate provider keys: %w", err)
	}
	return keys, nil
}

func loadClientKeys(ctx context.Context, conn *sql.DB) ([]domain.ClientKey, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT id, name, key_hash, key_prefix, allowed_models_json, allowed_ips_json,
		       rpm_limit, rpd_limit, tpm_limit, budget_limit, budget_used, budget_window_start, reset_period,
		       cache_enabled, compression_config_json
		FROM client_keys
		WHERE is_active = 1
	`)
	if err != nil {
		return nil, fmt.Errorf("store: query client keys: %w", err)
	}
	defer rows.Close()

	var keys []domain.ClientKey
	for rows.Next() {
		var (
			k               domain.ClientKey
			allowedJSON     sql.NullString
			allowedIPsJSON  sql.NullString
			budgetWindow    int64
			resetPeriod     string
			cacheEnabled    int
			compressionJSON sql.NullString
		)
		if err := rows.Scan(&k.ID, &k.Name, &k.KeyHash, &k.KeyPrefix, &allowedJSON, &allowedIPsJSON,
			&k.RPMLimit, &k.RPDLimit, &k.TPMLimit, &k.BudgetLimit, &k.BudgetUsed, &budgetWindow, &resetPeriod,
			&cacheEnabled, &compressionJSON); err != nil {
			return nil, fmt.Errorf("store: scan client key: %w", err)
		}
		if budgetWindow > 0 {
			k.BudgetWindowStart = time.Unix(budgetWindow, 0).UTC()
		}
		period, err := domain.ParseResetPeriod(resetPeriod)
		if err != nil {
			return nil, fmt.Errorf("store: client key %d: %w", k.ID, err)
		}
		k.ResetPeriod = period
		if allowedJSON.Valid {
			allowed, err := parseAllowedModels(allowedJSON.String)
			if err != nil {
				return nil, fmt.Errorf("store: client key %d: %w", k.ID, err)
			}
			k.AllowedModels = allowed
		}
		if allowedIPsJSON.Valid && allowedIPsJSON.String != "" {
			var values []string
			if err := json.Unmarshal([]byte(allowedIPsJSON.String), &values); err != nil {
				return nil, fmt.Errorf("store: client key %d allowed ips: %w", k.ID, err)
			}
			acl, err := domain.ParseIPACL(values)
			if err != nil {
				return nil, fmt.Errorf("store: client key %d: %w", k.ID, err)
			}
			k.AllowedIPs = acl
		}
		k.CacheEnabled = cacheEnabled == 1
		if compressionJSON.Valid {
			cfg, err := parseCompression(compressionJSON.String)
			if err != nil {
				return nil, fmt.Errorf("store: client key %d: %w", k.ID, err)
			}
			k.Compression = cfg
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate client keys: %w", err)
	}
	return keys, nil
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
