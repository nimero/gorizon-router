-- Per-day, per-model totals that survive request_logs purging.
CREATE TABLE IF NOT EXISTS daily_model_stats (
    day                   TEXT    NOT NULL,
    model                 TEXT    NOT NULL,
    requests              INTEGER NOT NULL DEFAULT 0,
    prompt_tokens         INTEGER NOT NULL DEFAULT 0,
    completion_tokens     INTEGER NOT NULL DEFAULT 0,
    cost_in_base_currency REAL    NOT NULL DEFAULT 0,
    PRIMARY KEY (day, model)
) STRICT;
