ALTER TABLE charity_groups
    ADD COLUMN responses_only BOOLEAN NOT NULL DEFAULT FALSE;

-- Enable the policy for the existing public GPT group. Persist it on the
-- enrollment so switches of the daily key or display name keep the policy.
UPDATE charity_groups cg
SET responses_only = TRUE
FROM groups g
WHERE cg.group_id = g.id
  AND g.deleted_at IS NULL
  AND g.platform = 'openai'
  AND g.name = '公益GPT组';
