-- Client IP audit, per-key IP allow-lists, daily request limits and
-- aggregator sub-provider routing.
ALTER TABLE client_keys ADD COLUMN allowed_ips_json TEXT;
ALTER TABLE client_keys ADD COLUMN rpd_limit INTEGER NOT NULL DEFAULT 0 CHECK (rpd_limit >= 0);

ALTER TABLE request_logs ADD COLUMN client_ip TEXT;
ALTER TABLE request_logs ADD COLUMN sub_provider TEXT;
ALTER TABLE request_logs ADD COLUMN is_stream INTEGER NOT NULL DEFAULT 0 CHECK (is_stream IN (0, 1));
ALTER TABLE request_logs ADD COLUMN saved_cost REAL NOT NULL DEFAULT 0;

ALTER TABLE models ADD COLUMN upstream_config_json TEXT;

CREATE INDEX IF NOT EXISTS idx_request_logs_client_ip ON request_logs(client_ip);
