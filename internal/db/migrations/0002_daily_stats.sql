-- daily_stats compactly preserves per-day, per-client-key totals before the
-- retention worker deletes request_logs older than 7 days (TZ module 9).
-- client_key_id is 0 for requests made without a client key, so the primary
-- key stays NOT NULL and repeated upserts add into exactly one row.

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
