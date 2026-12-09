ALTER TABLE models ADD COLUMN upstream_io_json TEXT;
ALTER TABLE models ADD COLUMN upstream_missing INTEGER NOT NULL DEFAULT 0;
