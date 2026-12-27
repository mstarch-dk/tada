-- A person can pause one run, and let it go on (TASK-21.18).

-- +goose Up
CREATE TABLE run_holds (
    run_id       uuid PRIMARY KEY REFERENCES runs ON DELETE CASCADE,
    asked_by     uuid NOT NULL REFERENCES people,
    reason       text CHECK (char_length(reason) BETWEEN 1 AND 2000),
    asked_at     timestamptz NOT NULL DEFAULT now(),
    signalled_at timestamptz -- the workflow was told to look here
);
COMMENT ON TABLE run_holds IS 'A pause that a person asked for and that is not in effect yet: the run still does its step. Then it becomes a row of run_waits';

ALTER TABLE run_waits DROP CONSTRAINT run_waits_kind_check;
ALTER TABLE run_waits ADD CONSTRAINT run_waits_kind_check CHECK (kind IN ('plan', 'question', 'pause'));
ALTER TABLE run_waits ADD COLUMN asked_by uuid REFERENCES people, ADD COLUMN reason text CHECK (char_length(reason) BETWEEN 1 AND 2000);
ALTER TABLE run_waits ADD CONSTRAINT pause_has_a_person CHECK ((kind = 'pause') = (asked_by IS NOT NULL) AND (kind = 'pause' OR reason IS NULL));
COMMENT ON COLUMN run_waits.asked_by IS 'Who paused the run. Only for a pause, like reason';
COMMENT ON TABLE run_waits IS 'Each time that a run waited for a person: for a yes to its plan, for answers, or because somebody paused it, and what the person said. The answer is not trusted';

ALTER TABLE agent_runs ADD COLUMN for_pause boolean NOT NULL DEFAULT false;
COMMENT ON COLUMN agent_runs.for_pause IS 'The interrupt belongs to a pause of the run, so the run goes on later. Otherwise an interrupt ends it';

-- +goose Down
UPDATE runs SET status = 'stopped', ended_at = now(), end_reason = 'it was paused, which this version of the database does not know'
WHERE status = 'waiting' AND id IN (SELECT run_id FROM run_waits WHERE kind = 'pause' AND answered_at IS NULL);
ALTER TABLE agent_runs DROP COLUMN for_pause;
DELETE FROM run_waits WHERE kind = 'pause';
ALTER TABLE run_waits DROP CONSTRAINT pause_has_a_person;
ALTER TABLE run_waits DROP COLUMN asked_by, DROP COLUMN reason;
ALTER TABLE run_waits DROP CONSTRAINT run_waits_kind_check;
ALTER TABLE run_waits ADD CONSTRAINT run_waits_kind_check CHECK (kind IN ('plan', 'question'));
COMMENT ON TABLE run_waits IS 'Each time that a run waited for a person: for a yes to its plan or for answers, and what the person said. The answer is not trusted';
DROP TABLE run_holds;
