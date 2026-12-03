CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_api_keys_team_id_created_at
    ON api_keys (team_id, created_at DESC)
    WHERE team_id IS NOT NULL AND deleted_at IS NULL;
