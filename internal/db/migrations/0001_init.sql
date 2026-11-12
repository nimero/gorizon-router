-- 0001_init.sql creates all ten tables from the Gorizon specification in one
-- transaction. Every table is STRICT so a wrong column type fails the insert
-- instead of silently coercing, and enum-like columns carry CHECK constraints
-- so an illegal status or modality cannot be written at all.
--
-- Timestamps are unix seconds (INTEGER): comparisons stay correct across
-- writers, and indexes on them are compact. NULL means "not set".

CREATE TABLE IF NOT EXISTS settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
) STRICT;

CREATE TABLE IF NOT EXISTS proxy_pools (
    id                 INTEGER PRIMARY KEY,
    name               TEXT NOT NULL UNIQUE,
    strategy           TEXT NOT NULL CHECK (strategy IN ('round_robin', 'random', 'sticky')),
    health_check_url   TEXT,
    check_interval_sec INTEGER NOT NULL DEFAULT 60 CHECK (check_interval_sec > 0)
) STRICT;

CREATE TABLE IF NOT EXISTS proxies (
    id              INTEGER PRIMARY KEY,
    pool_id         INTEGER NOT NULL REFERENCES proxy_pools(id) ON DELETE CASCADE,
    url             TEXT NOT NULL,
    protocol        TEXT NOT NULL CHECK (protocol IN ('http', 'https', 'socks5')),
    is_alive        INTEGER NOT NULL DEFAULT 1 CHECK (is_alive IN (0, 1)),
    latency_ms      INTEGER,
    last_checked_at INTEGER
) STRICT;

CREATE INDEX IF NOT EXISTS idx_proxies_pool ON proxies(pool_id);

CREATE TABLE IF NOT EXISTS providers (
    id                    INTEGER PRIMARY KEY,
    name                  TEXT NOT NULL UNIQUE,
    type                  TEXT NOT NULL,
    base_url              TEXT NOT NULL,
    icon_svg              TEXT,
    proxy_pool_id         INTEGER REFERENCES proxy_pools(id) ON DELETE SET NULL,
    kill_switch           INTEGER NOT NULL DEFAULT 0 CHECK (kill_switch IN (0, 1)),
    key_rotation_strategy TEXT NOT NULL DEFAULT 'round_robin' CHECK (key_rotation_strategy IN ('round_robin', 'least_used', 'failover')),
    auto_sync_models      INTEGER NOT NULL DEFAULT 1 CHECK (auto_sync_models IN (0, 1)),
    custom_headers_json   TEXT,
    is_enabled            INTEGER NOT NULL DEFAULT 1 CHECK (is_enabled IN (0, 1))
) STRICT;

CREATE TABLE IF NOT EXISTS provider_keys (
    id               INTEGER PRIMARY KEY,
    provider_id      INTEGER NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
    name             TEXT NOT NULL,
    api_key_or_token TEXT NOT NULL,
    sticky_proxy_id  INTEGER REFERENCES proxies(id) ON DELETE SET NULL,
    weight           INTEGER NOT NULL DEFAULT 1 CHECK (weight > 0),
    status           TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'cooldown', 'exhausted', 'disabled')),
    cooldown_until   INTEGER,
    quota_config_json TEXT,
    quota_state_json  TEXT,
    last_used_at      INTEGER
) STRICT;

CREATE INDEX IF NOT EXISTS idx_provider_keys_provider ON provider_keys(provider_id);

CREATE TABLE IF NOT EXISTS models (
    id             INTEGER PRIMARY KEY,
    provider_id    INTEGER NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
    model_id       TEXT NOT NULL,
    alias          TEXT,
    modality       TEXT NOT NULL CHECK (modality IN ('chat', 'embedding', 'tts', 'stt', 'image', 'video', 'rerank')),
    input_price    REAL NOT NULL DEFAULT 0 CHECK (input_price >= 0),
    output_price   REAL NOT NULL DEFAULT 0 CHECK (output_price >= 0),
    currency       TEXT NOT NULL DEFAULT 'USD',
    context_length INTEGER,
    is_enabled     INTEGER NOT NULL DEFAULT 1 CHECK (is_enabled IN (0, 1)),
    UNIQUE (provider_id, model_id)
) STRICT;

CREATE INDEX IF NOT EXISTS idx_models_provider ON models(provider_id);

CREATE TABLE IF NOT EXISTS combos (
    id           INTEGER PRIMARY KEY,
    name         TEXT NOT NULL UNIQUE,
    strategy     TEXT NOT NULL CHECK (strategy IN ('fallback', 'weighted_round_robin', 'least_latency', 'cheapest_first', 'conditional')),
    targets_json TEXT NOT NULL,
    config_json  TEXT
) STRICT;

CREATE TABLE IF NOT EXISTS client_keys (
    id                     INTEGER PRIMARY KEY,
    name                   TEXT NOT NULL,
    key_hash               TEXT NOT NULL UNIQUE,
    key_prefix             TEXT NOT NULL,
    allowed_models_json    TEXT,
    rpm_limit              INTEGER NOT NULL DEFAULT 0 CHECK (rpm_limit >= 0),
    tpm_limit              INTEGER NOT NULL DEFAULT 0 CHECK (tpm_limit >= 0),
    budget_limit           REAL NOT NULL DEFAULT 0 CHECK (budget_limit >= 0),
    budget_used            REAL NOT NULL DEFAULT 0 CHECK (budget_used >= 0),
    reset_period           TEXT NOT NULL DEFAULT 'never' CHECK (reset_period IN ('never', 'daily', 'monthly')),
    cache_enabled          INTEGER NOT NULL DEFAULT 0 CHECK (cache_enabled IN (0, 1)),
    compression_config_json TEXT,
    is_active              INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1))
) STRICT;

CREATE TABLE IF NOT EXISTS response_cache (
    hash              TEXT PRIMARY KEY,
    model             TEXT NOT NULL,
    modality          TEXT NOT NULL CHECK (modality IN ('chat', 'embedding', 'tts', 'stt', 'image', 'video', 'rerank')),
    response_blob     BLOB NOT NULL,
    prompt_tokens     INTEGER NOT NULL DEFAULT 0,
    completion_tokens INTEGER NOT NULL DEFAULT 0,
    created_at        INTEGER NOT NULL,
    expires_at        INTEGER NOT NULL,
    hit_count         INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE INDEX IF NOT EXISTS idx_response_cache_expires ON response_cache(expires_at);

CREATE TABLE IF NOT EXISTS request_logs (
    id                    INTEGER PRIMARY KEY,
    created_at            INTEGER NOT NULL,
    client_key_id         INTEGER,
    client_key_name       TEXT,
    provider_id           INTEGER,
    provider_key_id       INTEGER,
    provider_key_name     TEXT,
    model_requested       TEXT NOT NULL,
    model_used            TEXT NOT NULL,
    modality              TEXT NOT NULL CHECK (modality IN ('chat', 'embedding', 'tts', 'stt', 'image', 'video', 'rerank')),
    status_code           INTEGER NOT NULL,
    is_cache_hit          INTEGER NOT NULL DEFAULT 0 CHECK (is_cache_hit IN (0, 1)),
    ttft_ms               INTEGER,
    duration_ms           INTEGER NOT NULL DEFAULT 0,
    prompt_tokens         INTEGER NOT NULL DEFAULT 0,
    completion_tokens     INTEGER NOT NULL DEFAULT 0,
    saved_tokens          INTEGER NOT NULL DEFAULT 0,
    cost_in_base_currency REAL NOT NULL DEFAULT 0,
    proxy_used            TEXT,
    error_message         TEXT
) STRICT;

CREATE INDEX IF NOT EXISTS idx_request_logs_created_at ON request_logs(created_at);
CREATE INDEX IF NOT EXISTS idx_request_logs_client_key ON request_logs(client_key_id);
