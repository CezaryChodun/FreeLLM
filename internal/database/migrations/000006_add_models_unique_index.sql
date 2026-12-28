-- Deduplicate models before enforcing the identity used for config upserts.
-- Keep the oldest row so existing usage history for that row is preserved.
DELETE FROM models a
USING models b
WHERE a.id > b.id
  AND a.name = b.name
  AND a.provider = b.provider
  AND a.instance = b.instance;

CREATE UNIQUE INDEX IF NOT EXISTS models_name_provider_instance_key
    ON models (name, provider, instance);
