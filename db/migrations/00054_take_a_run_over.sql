-- A person can take a run over, go on with its change on their own machine, and
-- hand it back (TASK-21.18).

-- +goose Up
ALTER TABLE run_holds ADD COLUMN takeover boolean NOT NULL DEFAULT false;
COMMENT ON COLUMN run_holds.takeover IS 'The person takes the run over, and does not only pause it';
COMMENT ON TABLE run_holds IS 'A pause or a takeover that a person asked for and that is not in effect yet: the run still does its step. Then it becomes a row of run_waits';

ALTER TABLE run_waits DROP CONSTRAINT run_waits_kind_check;
ALTER TABLE run_waits ADD CONSTRAINT run_waits_kind_check CHECK (kind IN ('plan', 'question', 'pause', 'takeover'));
ALTER TABLE run_waits DROP CONSTRAINT pause_has_a_person;
ALTER TABLE run_waits ADD CONSTRAINT pause_has_a_person CHECK ((kind IN ('pause', 'takeover')) = (asked_by IS NOT NULL) AND (kind IN ('pause', 'takeover') OR reason IS NULL));
-- A person can take a run over after the answer to its last step, before it goes on.
ALTER TABLE run_waits DROP CONSTRAINT run_waits_step_id_key;
CREATE INDEX ON run_waits (step_id);
COMMENT ON COLUMN run_waits.asked_by IS 'Who paused the run or took it over. Only for these, like reason';
COMMENT ON COLUMN run_waits.reason IS 'Why, as the person says, or why tada gave a run back to the person who had taken it over';
COMMENT ON TABLE run_waits IS 'Each time that a run waited for a person: for a yes to its plan, for answers, or because somebody paused it or took it over, and what the person said. The answer is not trusted';

CREATE TABLE takeovers (
    run_id       uuid NOT NULL,
    number       integer NOT NULL,
    signalled_at timestamptz, -- the workflow was told to prepare the change
    ready_at     timestamptz,
    base_commit  text, -- of the product
    tree         text, -- with the change so far
    change       bytea, -- from base_commit to tree, as a compressed patch of git
    handed       bytea CHECK (octet_length(handed) <= 2097152), -- from tree to handed_tree, the same way
    handed_tree  text,
    landed_at    timestamptz, -- it is on the branch of the run
    PRIMARY KEY (run_id, number),
    FOREIGN KEY (run_id, number) REFERENCES run_waits ON DELETE CASCADE,
    CONSTRAINT ready_is_complete CHECK (num_nonnulls(ready_at, base_commit, tree, change) IN (0, 4)),
    CONSTRAINT handed_is_complete CHECK (num_nonnulls(handed, handed_tree) IN (0, 2) AND (handed IS NULL OR ready_at IS NOT NULL) AND (landed_at IS NULL OR handed IS NOT NULL))
);
COMMENT ON TABLE takeovers IS 'The change of a run that a person has taken over (run_waits), and the one that they handed back. Neither is trusted';

-- A person takes over through api, or the worker does it for them later: when a
-- run had begun to wait for something else. The worker prepares and commits.
GRANT SELECT, INSERT ON takeovers TO tada_api, tada_orchestrator_worker;
GRANT UPDATE (handed, handed_tree) ON takeovers TO tada_api;
GRANT UPDATE (signalled_at, ready_at, base_commit, tree, change, landed_at) ON takeovers TO tada_orchestrator_worker;
GRANT INSERT ON run_waits TO tada_api;
GRANT UPDATE (kind, questions, asked_by, reason, since) ON run_waits TO tada_api, tada_orchestrator_worker;
GRANT UPDATE (asked_by, reason, takeover, asked_at) ON run_holds TO tada_api;
GRANT UPDATE (admitted_at, deadline) ON runs TO tada_api;
-- The pull request says that a person made a part of the change.
GRANT SELECT ON takeovers TO tada_integrations;

-- +goose Down
REVOKE UPDATE (admitted_at, deadline) ON runs FROM tada_api;
REVOKE UPDATE (asked_by, reason, takeover, asked_at) ON run_holds FROM tada_api;
REVOKE UPDATE (kind, questions, asked_by, reason, since) ON run_waits FROM tada_api, tada_orchestrator_worker;
REVOKE INSERT ON run_waits FROM tada_api;
UPDATE runs SET status = 'stopped', ended_at = now(), end_reason = 'a person had taken it over, which this version of the database does not know'
WHERE status = 'waiting' AND id IN (SELECT run_id FROM run_waits WHERE kind = 'takeover' AND answered_at IS NULL);
DROP TABLE takeovers;
DELETE FROM run_waits WHERE kind = 'takeover';
DROP INDEX run_waits_step_id_idx;
ALTER TABLE run_waits ADD CONSTRAINT run_waits_step_id_key UNIQUE (step_id);
ALTER TABLE run_waits DROP CONSTRAINT pause_has_a_person;
ALTER TABLE run_waits ADD CONSTRAINT pause_has_a_person CHECK ((kind = 'pause') = (asked_by IS NOT NULL) AND (kind = 'pause' OR reason IS NULL));
ALTER TABLE run_waits DROP CONSTRAINT run_waits_kind_check;
ALTER TABLE run_waits ADD CONSTRAINT run_waits_kind_check CHECK (kind IN ('plan', 'question', 'pause'));
COMMENT ON COLUMN run_waits.asked_by IS 'Who paused the run. Only for a pause, like reason';
COMMENT ON COLUMN run_waits.reason IS NULL;
COMMENT ON TABLE run_waits IS 'Each time that a run waited for a person: for a yes to its plan, for answers, or because somebody paused it, and what the person said. The answer is not trusted';
DELETE FROM run_holds WHERE takeover;
ALTER TABLE run_holds DROP COLUMN takeover;
COMMENT ON TABLE run_holds IS 'A pause that a person asked for and that is not in effect yet: the run still does its step. Then it becomes a row of run_waits';
