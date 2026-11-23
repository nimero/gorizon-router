-- The Responses API is proxied only when the provider speaks it natively.
-- OpenAI providers get it by default; every other type opts in.
ALTER TABLE providers ADD COLUMN supports_responses INTEGER NOT NULL DEFAULT 0
    CHECK (supports_responses IN (0, 1));

UPDATE providers SET supports_responses = 1 WHERE type = 'openai';
