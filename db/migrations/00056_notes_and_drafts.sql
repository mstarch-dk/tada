-- What a pull request shows of the agents, and runs that were only too hard (TASK-30.3, ADR-0040).

-- +goose Up
ALTER TABLE runs
    ADD COLUMN notes jsonb CONSTRAINT notes_of_a_change CHECK (notes IS NULL OR staging_tree IS NOT NULL),
    ADD COLUMN too_hard boolean NOT NULL DEFAULT false CONSTRAINT too_hard_has_ended CHECK (NOT too_hard OR ended_at IS NOT NULL);
COMMENT ON COLUMN runs.notes IS 'The texts of agents that the pull request shows: cleaned, limited and scanned for secrets. The only way for such a text to GitHub. NULL: there are none';
COMMENT ON COLUMN runs.too_hard IS 'The agents worked, and the result was not good enough or cost too much. Says nothing against the repository, so such an end pauses nothing';
GRANT UPDATE (notes, too_hard) ON runs TO tada_orchestrator_worker;
-- It ends the runs of a planner, with the same query.
GRANT UPDATE (too_hard) ON runs TO tada_backlog_tools;

-- +goose Down
ALTER TABLE runs DROP COLUMN too_hard, DROP COLUMN notes;
