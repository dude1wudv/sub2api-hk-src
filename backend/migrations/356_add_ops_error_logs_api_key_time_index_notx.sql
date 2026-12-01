-- 356_add_ops_error_logs_api_key_time_index_notx.sql
-- An interrupted build can leave an invalid index that IF NOT EXISTS would skip.
DROP INDEX CONCURRENTLY IF EXISTS idx_ops_error_logs_api_key_time;

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_ops_error_logs_api_key_time
    ON ops_error_logs (api_key_id, created_at DESC)
    WHERE api_key_id IS NOT NULL;
