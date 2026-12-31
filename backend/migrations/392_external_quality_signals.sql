ALTER TABLE external_quality_history
    DROP CONSTRAINT external_quality_history_binding,
    ADD CONSTRAINT external_quality_history_binding CHECK (
        (group_id = 72 AND remote_group_id = 62) OR
        (group_id = 237 AND remote_group_id IN (170, 142)) OR
        (group_id = 208 AND remote_group_id = 151) OR
        (group_id = 252 AND remote_group_id IN (171, 219)) OR
        (group_id = 238 AND remote_group_id = 205) OR
        (group_id = 253 AND remote_group_id = 216)
    );

CREATE TABLE IF NOT EXISTS external_quality_signals (
    group_id BIGINT PRIMARY KEY CHECK (group_id IN (72, 237, 208, 252, 238, 253)),
    signals JSONB NOT NULL CHECK (jsonb_typeof(signals) = 'object' AND octet_length(signals::text) <= 4194304)
);
