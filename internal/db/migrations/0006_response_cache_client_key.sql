-- The response cache is disposable, and the old rows were shared by every
-- client key with no owner recorded. Recreate the table so each entry belongs
-- to the key that created it; deleting a key drops its cache via the FK.
DROP TABLE IF EXISTS response_cache;

CREATE TABLE response_cache (
    client_key_id     INTEGER NOT NULL REFERENCES client_keys(id) ON DELETE CASCADE,
    hash              TEXT NOT NULL,
    model             TEXT NOT NULL,
    modality          TEXT NOT NULL CHECK (modality IN ('chat', 'embedding', 'tts', 'stt', 'image', 'video', 'rerank')),
    content_type      TEXT NOT NULL DEFAULT 'application/json',
    response_blob     BLOB NOT NULL,
    prompt_tokens     INTEGER NOT NULL DEFAULT 0,
    completion_tokens INTEGER NOT NULL DEFAULT 0,
    created_at        INTEGER NOT NULL,
    expires_at        INTEGER NOT NULL,
    hit_count         INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (client_key_id, hash)
) STRICT;

CREATE INDEX IF NOT EXISTS idx_response_cache_expires ON response_cache(expires_at);
