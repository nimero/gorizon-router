-- Providers speak either the OpenAI or the Anthropic wire format. The default
-- follows the legacy type so existing Anthropic providers keep x-api-key auth.
ALTER TABLE providers ADD COLUMN api_protocol TEXT NOT NULL DEFAULT 'openai'
    CHECK (api_protocol IN ('openai', 'anthropic'));

UPDATE providers SET api_protocol = 'anthropic' WHERE type = 'anthropic';
