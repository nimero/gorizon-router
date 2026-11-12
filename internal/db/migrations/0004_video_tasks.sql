-- Video generation is asynchronous: the client polls GET with our task id,
-- and the router must know which provider and upstream task that id maps to.
CREATE TABLE IF NOT EXISTS video_tasks (
    task_id          TEXT PRIMARY KEY,
    client_key_id    INTEGER NOT NULL,
    provider_id      INTEGER NOT NULL,
    provider_key_id  INTEGER NOT NULL,
    upstream_task_id TEXT NOT NULL,
    created_at       INTEGER NOT NULL
) STRICT;
