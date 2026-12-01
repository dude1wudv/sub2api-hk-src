ALTER TABLE charity_pool_settings
    ADD COLUMN IF NOT EXISTS per_account_daily_limit_usd NUMERIC(20, 8) NOT NULL DEFAULT 5 CHECK (per_account_daily_limit_usd >= 0),
    ADD COLUMN IF NOT EXISTS per_account_max_concurrency INT NOT NULL DEFAULT 2 CHECK (per_account_max_concurrency >= 0),
    ADD COLUMN IF NOT EXISTS per_account_rpm_limit INT NOT NULL DEFAULT 20 CHECK (per_account_rpm_limit >= 0),
    ADD COLUMN IF NOT EXISTS min_github_account_age_days INT NOT NULL DEFAULT 30 CHECK (min_github_account_age_days >= 0),
    ALTER COLUMN auto_rotate_daily SET DEFAULT FALSE;

UPDATE charity_pool_settings
SET auto_rotate_daily = FALSE, updated_at = NOW()
WHERE auto_rotate_daily;

-- Expire legacy shared keys in place so historical usage still points to them.
UPDATE api_keys AS ak
SET status = 'expired', updated_at = NOW()
WHERE status <> 'expired'
  AND EXISTS (SELECT 1 FROM charity_groups AS cg WHERE cg.active_api_key_id = ak.id);

UPDATE charity_groups
SET active_api_key_id = NULL, updated_at = NOW()
WHERE active_api_key_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS charity_accounts (
    id BIGSERIAL PRIMARY KEY,
    github_user_id BIGINT NOT NULL UNIQUE,
    github_login TEXT NOT NULL,
    github_name TEXT NOT NULL DEFAULT '',
    github_avatar_url TEXT NOT NULL DEFAULT '',
    github_email TEXT NOT NULL DEFAULT '',
    github_created_at TIMESTAMPTZ NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'banned')),
    ban_reason TEXT NOT NULL DEFAULT '',
    daily_limit_usd_override NUMERIC(20, 8) CHECK (daily_limit_usd_override >= 0),
    max_concurrency_override INT CHECK (max_concurrency_override >= 0),
    rpm_limit_override INT CHECK (rpm_limit_override >= 0),
    bypass_age_check BOOLEAN NOT NULL DEFAULT FALSE,
    notes TEXT NOT NULL DEFAULT '',
    last_login_at TIMESTAMPTZ,
    last_login_ip VARCHAR(128) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_charity_accounts_login ON charity_accounts (LOWER(github_login));
CREATE INDEX IF NOT EXISTS idx_charity_accounts_status ON charity_accounts (status, id DESC);

CREATE TABLE IF NOT EXISTS charity_account_keys (
    id BIGSERIAL PRIMARY KEY,
    charity_account_id BIGINT NOT NULL REFERENCES charity_accounts(id) ON DELETE CASCADE,
    group_id BIGINT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    api_key_id BIGINT NOT NULL UNIQUE REFERENCES api_keys(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (charity_account_id, group_id)
);

CREATE INDEX IF NOT EXISTS idx_charity_account_keys_group ON charity_account_keys (group_id);

CREATE TABLE IF NOT EXISTS charity_daily_account_usage (
    usage_date DATE NOT NULL,
    charity_account_id BIGINT NOT NULL REFERENCES charity_accounts(id),
    total_cost_usd NUMERIC(20, 8) NOT NULL DEFAULT 0,
    request_count BIGINT NOT NULL DEFAULT 0,
    total_tokens BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (usage_date, charity_account_id)
);
