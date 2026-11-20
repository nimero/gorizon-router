-- Compatibility profiles for providers that differ slightly from the OpenAI
-- wire format. An empty object means no changes.
ALTER TABLE providers ADD COLUMN compat_json TEXT NOT NULL DEFAULT '{}';
