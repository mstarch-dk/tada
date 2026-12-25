-- A reviewer in the run (TASK-21.23, step B).

-- +goose Up
-- What it said about the change that went to staging. The step and its artifact
-- have the findings.
ALTER TABLE runs ADD COLUMN review text CHECK (review IN ('passed', 'blocked', 'none'));
ALTER TABLE runs ADD CONSTRAINT review_of_a_change CHECK (review IS NULL OR staging_tree IS NOT NULL);
COMMENT ON COLUMN runs.review IS 'What the reviewer said about the change in staging: passed, blocked (a finding that blocks still stands), or none (no usable review, so no reviewer has looked). NULL: the pipeline has no reviewer, or nothing is in staging. Only passed speaks for the change';

-- After a finding that is wrong, an agent leaves its change as it is.
ALTER TABLE agent_runs DROP CONSTRAINT agent_runs_ended_with_check;
ALTER TABLE agent_runs ADD CONSTRAINT agent_runs_ended_with_check CHECK (ended_with IN ('plan', 'question', 'split', 'nothing_to_do', 'unchanged'));

-- +goose Down
UPDATE agent_runs SET ended_with = 'question' WHERE ended_with = 'unchanged';
ALTER TABLE agent_runs DROP CONSTRAINT agent_runs_ended_with_check;
ALTER TABLE agent_runs ADD CONSTRAINT agent_runs_ended_with_check CHECK (ended_with IN ('plan', 'question', 'split', 'nothing_to_do'));
ALTER TABLE runs DROP COLUMN review;
