SET LOCAL lock_timeout = '5s';

ALTER TABLE api_keys ADD COLUMN IF NOT EXISTS team_id BIGINT REFERENCES teams(id) ON DELETE SET NULL;

CREATE OR REPLACE FUNCTION enqueue_api_key_auth_cache_invalidation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        PERFORM enqueue_auth_cache_invalidation(OLD.key);
        RETURN OLD;
    END IF;

    IF OLD.key IS DISTINCT FROM NEW.key
       OR OLD.status IS DISTINCT FROM NEW.status
       OR OLD.deleted_at IS DISTINCT FROM NEW.deleted_at
       OR OLD.user_id IS DISTINCT FROM NEW.user_id
       OR OLD.group_id IS DISTINCT FROM NEW.group_id
       OR OLD.team_id IS DISTINCT FROM NEW.team_id
       OR OLD.ip_whitelist IS DISTINCT FROM NEW.ip_whitelist
       OR OLD.ip_blacklist IS DISTINCT FROM NEW.ip_blacklist
       OR OLD.expires_at IS DISTINCT FROM NEW.expires_at THEN
        PERFORM enqueue_auth_cache_invalidation(OLD.key);
        IF NEW.deleted_at IS NULL AND NEW.key IS DISTINCT FROM OLD.key THEN
            PERFORM enqueue_auth_cache_invalidation(NEW.key);
        END IF;
    END IF;
    RETURN NEW;
END;
$$;

CREATE OR REPLACE FUNCTION enqueue_team_auth_cache_invalidation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    INSERT INTO auth_cache_invalidation_outbox (cache_key)
    SELECT encode(sha256(convert_to(k.key, 'UTF8')), 'hex')
    FROM api_keys AS k
    WHERE k.team_id = NEW.id AND k.deleted_at IS NULL AND k.key <> '';
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_teams_auth_cache_invalidation ON teams;
CREATE TRIGGER trg_teams_auth_cache_invalidation
AFTER UPDATE OF status, deleted_at, daily_limit_usd, monthly_limit_usd ON teams
FOR EACH ROW WHEN (
    OLD.status IS DISTINCT FROM NEW.status
    OR OLD.deleted_at IS DISTINCT FROM NEW.deleted_at
    OR OLD.daily_limit_usd IS DISTINCT FROM NEW.daily_limit_usd
    OR OLD.monthly_limit_usd IS DISTINCT FROM NEW.monthly_limit_usd
) EXECUTE FUNCTION enqueue_team_auth_cache_invalidation();

CREATE OR REPLACE FUNCTION enqueue_team_member_auth_cache_invalidation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    target_team_id BIGINT;
    target_user_id BIGINT;
BEGIN
    IF TG_OP = 'DELETE' THEN
        target_team_id := OLD.team_id;
        target_user_id := OLD.user_id;
    ELSE
        target_team_id := NEW.team_id;
        target_user_id := NEW.user_id;
    END IF;

    INSERT INTO auth_cache_invalidation_outbox (cache_key)
    SELECT encode(sha256(convert_to(k.key, 'UTF8')), 'hex')
    FROM api_keys AS k
    WHERE k.team_id = target_team_id AND k.user_id = target_user_id
      AND k.deleted_at IS NULL AND k.key <> '';
    RETURN NULL;
END;
$$;

DROP TRIGGER IF EXISTS trg_team_members_auth_cache_invalidation ON team_members;
CREATE TRIGGER trg_team_members_auth_cache_invalidation
AFTER INSERT OR UPDATE OF role, status, quota_limit, deleted_at OR DELETE ON team_members
FOR EACH ROW EXECUTE FUNCTION enqueue_team_member_auth_cache_invalidation();
