-- What the fixed bug-fix flow needs (TASK-12.10).

-- +goose Up
-- A person starts a run in api, which does not reach Forgejo. The worker adds
-- the commit when it begins.
ALTER TABLE runs
    ALTER COLUMN base_commit DROP NOT NULL,
    ADD CONSTRAINT running_has_base CHECK (base_commit IS NOT NULL OR status IN ('queued', 'failed', 'stopped')),
    -- What the person chose, such as the agent and the model; internal/bugfix has the fields.
    ADD COLUMN settings jsonb NOT NULL DEFAULT '{}' CHECK (octet_length(settings::text) <= 4096),
    -- The change in staging. Its gate results belong to this tree.
    ADD COLUMN staging_commit text CHECK (staging_commit ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    ADD COLUMN staging_tree text CHECK (staging_tree ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    ADD CONSTRAINT staging_is_complete CHECK ((staging_commit IS NULL) = (staging_tree IS NULL));

-- +goose Down
ALTER TABLE runs
    DROP COLUMN staging_commit,
    DROP COLUMN staging_tree,
    DROP COLUMN settings,
    DROP CONSTRAINT running_has_base;
UPDATE runs SET base_commit = repeat('0', 40) WHERE base_commit IS NULL; -- such a run never began
ALTER TABLE runs ALTER COLUMN base_commit SET NOT NULL;
