-- tada starts released items by itself (TASK-29.6, ADR-0038). Only new columns,
-- so that an older service still works.

-- +goose Up
ALTER TABLE repositories ADD COLUMN start_settings jsonb CHECK (jsonb_typeof(start_settings) = 'object');
COMMENT ON COLUMN repositories.start_settings IS 'The settings of a run that tada starts by itself, as in runs.settings. NULL: it starts none here';

ALTER TABLE runs ADD COLUMN pull_packages boolean NOT NULL DEFAULT false;
COMMENT ON COLUMN runs.pull_packages IS 'Whether the person who started or released it had the right to pull packages when it began (ADR-0021)';

-- +goose Down
ALTER TABLE runs DROP COLUMN pull_packages;
ALTER TABLE repositories DROP COLUMN start_settings;
