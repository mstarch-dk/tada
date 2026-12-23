-- +goose Up
-- A planner ends with the drafts that it stored with a tool, and not with a
-- change or a file. An agent that finished still needs one of the three.
ALTER TABLE agent_runs ADD COLUMN output_tool text CHECK (output_tool <> '');
ALTER TABLE agent_runs DROP CONSTRAINT finished_has_result;
ALTER TABLE agent_runs ADD CONSTRAINT finished_has_result
    CHECK (reason <> 'finished' OR patch_artifact_id IS NOT NULL OR output_file IS NOT NULL OR output_tool IS NOT NULL);
COMMENT ON COLUMN agent_runs.output_tool IS 'The tool with which the agent had to store its result instead of a change. What it stored is in the backlog';

-- +goose Down
ALTER TABLE agent_runs DROP CONSTRAINT finished_has_result;
UPDATE agent_runs SET reason = 'failed', detail = 'finished with a tool, which this version of the database does not know'
WHERE reason = 'finished' AND patch_artifact_id IS NULL AND output_file IS NULL;
ALTER TABLE agent_runs ADD CONSTRAINT finished_has_result CHECK (reason <> 'finished' OR patch_artifact_id IS NOT NULL OR output_file IS NOT NULL);
ALTER TABLE agent_runs DROP COLUMN output_tool;
