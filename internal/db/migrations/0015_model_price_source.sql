ALTER TABLE models ADD COLUMN price_source TEXT NOT NULL DEFAULT 'sync'
    CHECK (price_source IN ('sync', 'manual'));
