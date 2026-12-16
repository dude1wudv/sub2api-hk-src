ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS upstream_first_byte_ms integer;
ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS downstream_write_ms integer;
