-- Video task mappings are needed only for polling and must not outlive their
-- owner. Drop rows whose key/provider already disappeared, then rebuild the
-- table with cascading foreign keys and an age index for retention.
CREATE TABLE video_tasks_new (
    task_id          TEXT PRIMARY KEY,
    client_key_id    INTEGER NOT NULL REFERENCES client_keys(id) ON DELETE CASCADE,
    provider_id      INTEGER NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
    provider_key_id  INTEGER NOT NULL REFERENCES provider_keys(id) ON DELETE CASCADE,
    upstream_task_id TEXT NOT NULL,
    created_at       INTEGER NOT NULL
) STRICT;

INSERT INTO video_tasks_new (
    task_id, client_key_id, provider_id, provider_key_id, upstream_task_id, created_at
)
SELECT v.task_id, v.client_key_id, v.provider_id, v.provider_key_id, v.upstream_task_id, v.created_at
FROM video_tasks v
WHERE EXISTS (SELECT 1 FROM client_keys c WHERE c.id = v.client_key_id)
  AND EXISTS (SELECT 1 FROM providers p WHERE p.id = v.provider_id)
  AND EXISTS (SELECT 1 FROM provider_keys k WHERE k.id = v.provider_key_id);

DROP TABLE video_tasks;
ALTER TABLE video_tasks_new RENAME TO video_tasks;
CREATE INDEX idx_video_tasks_created_at ON video_tasks(created_at);
CREATE INDEX idx_video_tasks_client_created ON video_tasks(client_key_id, created_at);
