ALTER TABLE external_quality_history
    DROP CONSTRAINT external_quality_history_binding,
    ADD CONSTRAINT external_quality_history_binding CHECK (
        (group_id = 72 AND remote_group_id = 62) OR
        (group_id = 237 AND remote_group_id IN (170, 142)) OR
        (group_id = 208 AND remote_group_id = 151) OR
        (group_id = 252 AND remote_group_id = 171) OR
        (group_id = 238 AND remote_group_id = 205)
    );
