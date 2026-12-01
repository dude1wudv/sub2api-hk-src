SET LOCAL lock_timeout = '5s';

ALTER TABLE api_keys
    ADD COLUMN IF NOT EXISTS downstream_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS downstream_slug VARCHAR(64),
    ADD COLUMN IF NOT EXISTS downstream_title VARCHAR(100) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS downstream_username VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS downstream_password_hash VARCHAR(255) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS downstream_credential_version INTEGER NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS downstream_rate_multiplier DECIMAL(10,4) NOT NULL DEFAULT 1.0000,
    ADD COLUMN IF NOT EXISTS downstream_since TIMESTAMPTZ;

CREATE UNIQUE INDEX IF NOT EXISTS idx_api_keys_downstream_slug
    ON api_keys (downstream_slug)
    WHERE downstream_slug IS NOT NULL AND deleted_at IS NULL;

ALTER TABLE usage_logs
    ADD COLUMN IF NOT EXISTS downstream_rate_multiplier DECIMAL(10,4),
    ADD COLUMN IF NOT EXISTS downstream_cost DECIMAL(20,10);
