-- A run can wait for a person after its plan, or at a question of its agent
-- (TASK-21.15, ADR-0040).

-- +goose Up
ALTER TABLE runs ADD COLUMN waits text NOT NULL DEFAULT 'never' CHECK (waits IN ('never', 'plan', 'questions'));
COMMENT ON COLUMN runs.waits IS 'Where the run waits for a person: never, after its plan, or also at each question of its agent. Read at each such point, so a change counts from the next one on';

ALTER TABLE steps ADD COLUMN only_plan boolean;
COMMENT ON COLUMN steps.only_plan IS 'The agent of this step had to leave a plan and no change. Fixed when it begins. NULL: not asked';

ALTER TABLE agent_runs DROP CONSTRAINT agent_runs_ended_with_check;
ALTER TABLE agent_runs ADD CONSTRAINT agent_runs_ended_with_check CHECK (ended_with IN ('plan', 'question', 'split', 'nothing_to_do'));

CREATE TABLE run_waits (
    run_id      uuid NOT NULL REFERENCES runs ON DELETE CASCADE,
    number      integer NOT NULL CHECK (number > 0),
    step_id     uuid NOT NULL UNIQUE REFERENCES steps ON DELETE CASCADE, -- of the agent, whose plan the person reads
    kind        text NOT NULL CHECK (kind IN ('plan', 'question')),
    questions   integer[] NOT NULL DEFAULT '{}', -- their numbers on the item
    since       timestamptz NOT NULL DEFAULT now(),
    answer      text CHECK (char_length(answer) <= 200000), -- as the agent gets it; empty for a plain yes to a plan
    answered_by uuid REFERENCES people,
    answered_at timestamptz,
    resumed_at  timestamptz, -- the workflow has noticed the answer, or the end of the run
    moved       text CHECK (char_length(moved) BETWEEN 1 AND 20000), -- what changed in staging meanwhile
    PRIMARY KEY (run_id, number),
    CONSTRAINT answer_is_complete CHECK (num_nonnulls(answer, answered_by, answered_at) IN (0, 3))
);
CREATE INDEX ON run_waits (run_id) WHERE resumed_at IS NULL;
COMMENT ON TABLE run_waits IS 'Each time that a run waited for a person: for a yes to its plan or for answers, and what the person said. The answer is not trusted';

-- The item of a run that waits is in needs_info, and keeps its release: tada goes
-- on with it after the answer.
ALTER TABLE work_items DROP CONSTRAINT released_can_begin;
ALTER TABLE work_items ADD CONSTRAINT released_can_begin CHECK (released_at IS NULL OR state IN ('ready', 'in_progress', 'needs_info'));

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION prepare_item() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    prefix text;
BEGIN
    IF TG_OP = 'INSERT' THEN
        -- A service from before 00022 writes that.
        IF NEW.type = 'bug_fix' THEN
            NEW.type := 'bug';
        END IF;
        SELECT item_prefix INTO prefix FROM backlogs WHERE repository_id = NEW.repository_id FOR NO KEY UPDATE;
        IF NEW.number IS NULL THEN
            SELECT prefix || '-' || 1 + coalesce(max(substring(number FROM '-([0-9]+)')::bigint), 0) INTO NEW.number
            FROM item_numbers WHERE repository_id = NEW.repository_id AND split_part(number, '-', 1) = prefix;
        END IF;
        INSERT INTO item_numbers (repository_id, number) VALUES (NEW.repository_id, NEW.number);
        RETURN NEW;
    END IF;

    IF (NEW.id, NEW.repository_id, NEW.number) IS DISTINCT FROM (OLD.id, OLD.repository_id, OLD.number) THEN
        RAISE EXCEPTION 'an item keeps its number and its repository' USING ERRCODE = 'check_violation', CONSTRAINT = 'item_keeps_its_number';
    END IF;
    NEW.version := OLD.version + 1;
    IF NEW.updated_at = OLD.updated_at THEN
        NEW.updated_at := now();
    END IF;
    IF NEW.state <> 'in_progress' THEN
        NEW.taken_by := NULL;
        NEW.taken_at := NULL;
    END IF;
    IF NEW.state <> 'declined' THEN
        NEW.decline_reason := NULL;
    END IF;
    -- Whatever comes back, such as a failed item, needs a new decision. The item
    -- of a run that waits for an answer has not come back.
    IF NEW.state NOT IN ('ready', 'in_progress')
        AND NOT (NEW.state = 'needs_info' AND EXISTS (SELECT FROM runs r WHERE r.work_item_id = NEW.id AND r.status = 'waiting')) THEN
        NEW.released_at := NULL;
        NEW.released_by := NULL;
        NEW.release_type := NULL;
        NEW.release_mode := NULL;
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd

-- +goose Down
UPDATE runs SET status = 'stopped', ended_at = now(), end_reason = 'it waited for a person, which this version of the database does not know' WHERE status = 'waiting';
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION prepare_item() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    prefix text;
BEGIN
    IF TG_OP = 'INSERT' THEN
        -- A service from before this migration writes that.
        IF NEW.type = 'bug_fix' THEN
            NEW.type := 'bug';
        END IF;
        SELECT item_prefix INTO prefix FROM backlogs WHERE repository_id = NEW.repository_id FOR NO KEY UPDATE;
        IF NEW.number IS NULL THEN
            SELECT prefix || '-' || 1 + coalesce(max(substring(number FROM '-([0-9]+)')::bigint), 0) INTO NEW.number
            FROM item_numbers WHERE repository_id = NEW.repository_id AND split_part(number, '-', 1) = prefix;
        END IF;
        INSERT INTO item_numbers (repository_id, number) VALUES (NEW.repository_id, NEW.number);
        RETURN NEW;
    END IF;

    IF (NEW.id, NEW.repository_id, NEW.number) IS DISTINCT FROM (OLD.id, OLD.repository_id, OLD.number) THEN
        RAISE EXCEPTION 'an item keeps its number and its repository' USING ERRCODE = 'check_violation', CONSTRAINT = 'item_keeps_its_number';
    END IF;
    NEW.version := OLD.version + 1;
    IF NEW.updated_at = OLD.updated_at THEN
        NEW.updated_at := now();
    END IF;
    IF NEW.state <> 'in_progress' THEN
        NEW.taken_by := NULL;
        NEW.taken_at := NULL;
    END IF;
    IF NEW.state <> 'declined' THEN
        NEW.decline_reason := NULL;
    END IF;
    -- Whatever comes back, such as a failed item, needs a new decision.
    IF NEW.state NOT IN ('ready', 'in_progress') THEN
        NEW.released_at := NULL;
        NEW.released_by := NULL;
        NEW.release_type := NULL;
        NEW.release_mode := NULL;
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
UPDATE work_items SET updated_at = now() WHERE state = 'needs_info' AND released_at IS NOT NULL; -- the trigger ends the release
ALTER TABLE work_items DROP CONSTRAINT released_can_begin;
ALTER TABLE work_items ADD CONSTRAINT released_can_begin CHECK (released_at IS NULL OR state IN ('ready', 'in_progress'));
DROP TABLE run_waits;
UPDATE agent_runs SET ended_with = 'question' WHERE ended_with = 'plan';
ALTER TABLE agent_runs DROP CONSTRAINT agent_runs_ended_with_check;
ALTER TABLE agent_runs ADD CONSTRAINT agent_runs_ended_with_check CHECK (ended_with IN ('question', 'split', 'nothing_to_do'));
ALTER TABLE steps DROP COLUMN only_plan;
ALTER TABLE runs DROP COLUMN waits;
