-- Aggregates for the response cache are trigger-maintained, so Store can
-- enforce a byte/row budget with one stats read instead of scanning blobs.
CREATE TABLE response_cache_stats (
    id          INTEGER PRIMARY KEY CHECK (id = 1),
    total_rows  INTEGER NOT NULL DEFAULT 0 CHECK (total_rows >= 0),
    total_bytes INTEGER NOT NULL DEFAULT 0 CHECK (total_bytes >= 0)
) STRICT;

INSERT INTO response_cache_stats (id, total_rows, total_bytes)
SELECT 1, COUNT(*), COALESCE(SUM(LENGTH(response_blob)), 0) FROM response_cache;

CREATE TRIGGER response_cache_stats_insert
AFTER INSERT ON response_cache
BEGIN
    UPDATE response_cache_stats
    SET total_rows = total_rows + 1,
        total_bytes = total_bytes + LENGTH(NEW.response_blob)
    WHERE id = 1;
END;

CREATE TRIGGER response_cache_stats_delete
AFTER DELETE ON response_cache
BEGIN
    UPDATE response_cache_stats
    SET total_rows = total_rows - 1,
        total_bytes = total_bytes - LENGTH(OLD.response_blob)
    WHERE id = 1;
END;

CREATE TRIGGER response_cache_stats_update
AFTER UPDATE OF response_blob ON response_cache
BEGIN
    UPDATE response_cache_stats
    SET total_bytes = total_bytes - LENGTH(OLD.response_blob) + LENGTH(NEW.response_blob)
    WHERE id = 1;
END;

CREATE INDEX IF NOT EXISTS idx_response_cache_created ON response_cache(created_at, hit_count);
