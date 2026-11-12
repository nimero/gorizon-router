-- Per-day, per-client-key totals that survive request_logs purging.
-- client_key_id 0 means the request had no client key.

CREATE TABLE IF NOT EXISTS daily_stats (
    day                   TEXT    NOT NULL, -- UTC date, YYYY-MM-DD
    client_key_id         INTEGER NOT NULL, -- 0 = request without a client key
    requests              INTEGER NOT NULL DEFAULT 0,
    prompt_tokens         INTEGER NOT NULL DEFAULT 0,
    completion_tokens     INTEGER NOT NULL DEFAULT 0,
    saved_tokens          INTEGER NOT NULL DEFAULT 0,
    cost_in_base_currency REAL    NOT NULL DEFAULT 0,
    PRIMARY KEY (day, client_key_id)
) STRICT;
