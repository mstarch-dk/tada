-- The work of an agent in a step (TASK-12.7).

-- +goose Up
-- Why an answer ended, as the provider says it, or over_budget for a call that
-- was refused for that. An agent can take a cut-off answer for a finished one.
ALTER TABLE model_calls ADD COLUMN stop_reason text CHECK (char_length(stop_reason) <= 100);

CREATE TABLE agent_runs (
    step_id                uuid PRIMARY KEY REFERENCES steps,
    executor               text NOT NULL,
    -- How far the events were read. It changes together with agent_events.
    position               text NOT NULL DEFAULT '' CHECK (char_length(position) <= 200),
    event_count            bigint NOT NULL DEFAULT 0 CHECK (event_count >= 0),
    sandbox_created_at     timestamptz, -- NULL: the agent cannot have started
    interrupt_requested_at timestamptz,
    reason                 text CHECK (reason IN (
                               'finished', 'interrupted', 'over_limit', 'failed', 'sandbox_limit', 'sandbox_lost')),
    detail                 text CHECK (char_length(detail) <= 2000),
    patch_artifact_id      uuid REFERENCES artifacts,
    ended_at               timestamptz,
    CONSTRAINT ended_has_reason CHECK ((ended_at IS NULL) = (reason IS NULL)),
    CONSTRAINT finished_has_patch CHECK (reason <> 'finished' OR patch_artifact_id IS NOT NULL)
);
CREATE INDEX ON agent_runs (patch_artifact_id);
COMMENT ON TABLE agent_runs IS 'How far the agent of a step was followed, and why it stopped';

CREATE TABLE agent_events (
    step_id     uuid NOT NULL REFERENCES agent_runs,
    number      bigint NOT NULL CHECK (number > 0),
    type        text NOT NULL, -- in tada's schema, such as tool_call
    occurred_at timestamptz NOT NULL, -- by the clock of the sandbox
    data        jsonb NOT NULL CHECK (octet_length(data::text) <= 32768),
    PRIMARY KEY (step_id, number)
);
COMMENT ON TABLE agent_events IS 'What an agent said and did, shortened. Claims of the agent, not evidence';

-- +goose Down
DROP TABLE agent_events;
DROP TABLE agent_runs;
ALTER TABLE model_calls DROP COLUMN stop_reason;
