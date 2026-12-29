-- Existing plans retain provider defaults. Rollback can ignore both columns.
SET LOCAL lock_timeout = '5s';
ALTER TABLE scheduled_test_plans
    ADD COLUMN IF NOT EXISTS reasoning_effort text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS max_output_tokens integer NOT NULL DEFAULT 0;
