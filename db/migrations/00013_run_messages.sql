-- Messages from people to the agent of a step (TASK-12.13). api stores them,
-- and the worker that follows the agent gives them to it.

-- +goose Up
CREATE TABLE run_messages (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    -- Deleted with the step, when its run is deleted (ADR-0027).
    step_id      uuid NOT NULL REFERENCES agent_runs ON DELETE CASCADE,
    person_id    uuid NOT NULL REFERENCES people,
    text         text NOT NULL CHECK (char_length(text) BETWEEN 1 AND 65536),
    created_at   timestamptz NOT NULL DEFAULT now(),
    -- NULL: the agent has not got it yet. It does not get it after its end.
    delivered_at timestamptz
);
CREATE INDEX ON run_messages (step_id, created_at);
CREATE INDEX ON run_messages (person_id);
COMMENT ON TABLE run_messages IS 'What a person told the agent of a step, and when the agent got it';

-- +goose Down
DROP TABLE run_messages;
