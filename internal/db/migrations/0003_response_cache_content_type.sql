-- Responses are not always JSON: TTS and image endpoints return binary bodies.
-- Replaying them with the wrong type would corrupt the client experience.
ALTER TABLE response_cache ADD COLUMN content_type TEXT NOT NULL DEFAULT 'application/json';
