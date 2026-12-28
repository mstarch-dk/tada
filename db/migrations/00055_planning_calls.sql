-- Models also work on the backlog itself, outside of runs: they help to make
-- items ready (TASK-31.7, ADR-0050). That has a budget of its own, and its cost
-- is known for each item.

-- +goose Up
CREATE TABLE planning_work (
    id                   uuid PRIMARY KEY DEFAULT uuidv7(),
    repository_id        uuid NOT NULL REFERENCES repositories,
    -- What it was for. NULL: the item was not stored yet, or was deleted.
    item_id              uuid REFERENCES work_items ON DELETE SET NULL,
    kind                 text NOT NULL CHECK (kind ~ '^[a-z][a-z_]{2,39}$'), -- such as criteria
    cost_limit_microeuro bigint NOT NULL CHECK (cost_limit_microeuro > 0),
    created_at           timestamptz NOT NULL DEFAULT now(),
    ended_at             timestamptz -- no call from here on
);
CREATE INDEX ON planning_work (item_id);
COMMENT ON TABLE planning_work IS 'Work of a model on the backlog itself, outside of runs. It has the cost, and never a text';

ALTER TABLE model_calls
    ALTER COLUMN step_id DROP NOT NULL,
    ADD COLUMN planning_id uuid REFERENCES planning_work,
    ADD CONSTRAINT for_a_step_or_planning CHECK (num_nonnulls(step_id, planning_id) = 1);
CREATE INDEX ON model_calls (planning_id) WHERE planning_id IS NOT NULL;

ALTER TABLE run_controls
    ADD COLUMN planning_cost_microeuro bigint NOT NULL DEFAULT 1000000 CHECK (planning_cost_microeuro > 0);
COMMENT ON COLUMN run_controls.planning_cost_microeuro IS 'For all planning in 24 hours. It counts in day_cost_microeuro too';

CREATE TABLE criteria_questions (
    planning_id uuid PRIMARY KEY REFERENCES planning_work ON DELETE CASCADE,
    person_id   uuid NOT NULL REFERENCES people,
    given       jsonb NOT NULL CHECK (octet_length(given::text) <= 1048576), -- the texts that the model reads
    asked_at    timestamptz NOT NULL DEFAULT now(),
    taken_at    timestamptz, -- a worker asks the model
    ended_at    timestamptz,
    answer      jsonb CHECK (octet_length(answer::text) <= 262144),
    problem     text CHECK (char_length(problem) <= 2000), -- why there is no answer
    CONSTRAINT ended_with_one CHECK ((ended_at IS NOT NULL) = (num_nonnulls(answer, problem) = 1) AND num_nonnulls(answer, problem) <= 1)
);
-- A person asks one question at a time.
CREATE UNIQUE INDEX one_open_question ON criteria_questions (person_id) WHERE ended_at IS NULL;
COMMENT ON TABLE criteria_questions IS 'Questions of people for acceptance criteria, and what a model proposed. Deleted after a day';

GRANT SELECT, INSERT ON planning_work, criteria_questions TO tada_api;
GRANT UPDATE (item_id) ON planning_work TO tada_api;
GRANT SELECT ON planning_work, criteria_questions TO tada_orchestrator_worker;
GRANT UPDATE (ended_at) ON planning_work TO tada_orchestrator_worker;
GRANT UPDATE (taken_at, ended_at, answer, problem) ON criteria_questions TO tada_orchestrator_worker;
GRANT DELETE ON criteria_questions TO tada_orchestrator_worker;
GRANT UPDATE (planning_cost_microeuro) ON run_controls TO tada_orchestrator_worker;
GRANT SELECT ON planning_work, run_controls TO tada_model_gateway;

-- +goose Down
DELETE FROM model_calls WHERE planning_id IS NOT NULL;
ALTER TABLE model_calls DROP CONSTRAINT for_a_step_or_planning, DROP COLUMN planning_id, ALTER COLUMN step_id SET NOT NULL;
ALTER TABLE run_controls DROP COLUMN planning_cost_microeuro;
DROP TABLE criteria_questions;
DROP TABLE planning_work;
