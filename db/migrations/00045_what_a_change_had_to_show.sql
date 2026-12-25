-- What a change of the general pipeline had to show (TASK-21.23, step C, ADR-0039).

-- +goose Up
-- Written with the change, so that a later version of the definitions changes
-- nothing for one that waits. It has no text of a finding.
ALTER TABLE runs ADD COLUMN requirements jsonb CONSTRAINT requirements_of_a_change CHECK (requirements IS NULL OR staging_tree IS NOT NULL);
COMMENT ON COLUMN runs.requirements IS 'The gates that applied to the change, those that did not and why, whether a reviewer had to look, and the numbers of the criteria that it doubts. NULL: a run of another pipeline than work, or from before this. The promotion then asks for its fixed list of gates';
COMMENT ON COLUMN approvals.in_spite_of IS 'What did not pass for this tree, and the person accepted: gates that failed, and reviewer:blocked or reviewer:missing';

-- +goose Down
-- An older tada asks these changes for its fixed list of gates.
ALTER TABLE runs DROP COLUMN requirements;
COMMENT ON COLUMN approvals.in_spite_of IS 'The gates that failed for this tree, and that the person accepted';
