CREATE INDEX IF NOT EXISTS idx_request_logs_model_created
    ON request_logs(model_requested, created_at);
CREATE INDEX IF NOT EXISTS idx_request_logs_provider_key_created
    ON request_logs(provider_key_id, created_at);
CREATE INDEX IF NOT EXISTS idx_request_logs_status_created
    ON request_logs(status_code, created_at);
