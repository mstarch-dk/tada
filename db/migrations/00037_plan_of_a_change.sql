-- An agent leaves a plan next to its change, and can end a run in another way
-- than with a change (TASK-21.29, ADR-0039).

-- +goose Up
CREATE TABLE plan_versions (
    step_id uuid NOT NULL REFERENCES steps ON DELETE CASCADE,
    number  integer NOT NULL CHECK (number > 0),
    seen_at timestamptz NOT NULL DEFAULT now(), -- by tada; the agent does not choose it
    sha256  text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'), -- of the file without secrets
    content jsonb CHECK (jsonb_typeof(content) = 'object'), -- as the artifact plan has it
    problem text CHECK (char_length(problem) BETWEEN 1 AND 2000), -- why tada cannot use the file
    PRIMARY KEY (step_id, number),
    CONSTRAINT content_or_problem CHECK (num_nonnulls(content, problem) = 1)
);
COMMENT ON TABLE plan_versions IS 'Each version of the plan of an agent that tada saw while the agent worked. The last one is also the artifact plan. The text is from the agent and not trusted';
REVOKE UPDATE, DELETE ON plan_versions FROM tada_service;

CREATE VIEW plan_assumptions AS
SELECT v.step_id, a.text, min(v.number)::integer AS first_version, max(v.number)::integer AS last_version, min(v.seen_at)::timestamptz AS seen_at
FROM plan_versions v CROSS JOIN LATERAL jsonb_array_elements_text(v.content -> 'assumptions') AS a (text)
GROUP BY v.step_id, a.text;
COMMENT ON VIEW plan_assumptions IS 'Each assumption of an agent, with the first and the last version of its plan that has it, and when tada saw it first';

ALTER TABLE agent_runs ADD COLUMN ended_with text CHECK (ended_with IN ('question', 'split', 'nothing_to_do'));
ALTER TABLE agent_runs DROP CONSTRAINT finished_has_result;
ALTER TABLE agent_runs ADD CONSTRAINT finished_has_result
    CHECK (reason <> 'finished' OR num_nonnulls(patch_artifact_id, output_file, output_tool, ended_with) > 0);
ALTER TABLE agent_runs ADD CONSTRAINT only_finished_ends_with CHECK (ended_with IS NULL OR reason = 'finished');
COMMENT ON COLUMN agent_runs.ended_with IS 'How the plan of the agent ends the run without a change. NULL for a change';

ALTER TABLE runs ADD COLUMN ended_with text CHECK (ended_with IN ('question', 'split', 'nothing_to_do'));
ALTER TABLE runs ADD CONSTRAINT only_stopped_ends_with CHECK (ended_with IS NULL OR status = 'stopped');
COMMENT ON COLUMN runs.ended_with IS 'The agent ended the run without a change: with a question, a proposal to split the item, or nothing to do. NULL for every other run';

-- +goose Down
ALTER TABLE runs DROP COLUMN ended_with;
ALTER TABLE agent_runs DROP CONSTRAINT finished_has_result;
UPDATE agent_runs SET reason = 'failed', detail = 'ended without a change, which this version of the database does not know', ended_with = NULL
WHERE reason = 'finished' AND patch_artifact_id IS NULL AND output_file IS NULL AND output_tool IS NULL;
ALTER TABLE agent_runs ADD CONSTRAINT finished_has_result
    CHECK (reason <> 'finished' OR patch_artifact_id IS NOT NULL OR output_file IS NOT NULL OR output_tool IS NOT NULL);
ALTER TABLE agent_runs DROP COLUMN ended_with;
DROP VIEW plan_assumptions;
DROP TABLE plan_versions;
