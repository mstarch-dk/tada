-- +goose Up
-- An agent such as the reviewer ends with a file and not with a change. An
-- agent that finished still needs one of the two.
ALTER TABLE agent_runs ADD COLUMN output_file text CHECK (output_file <> '');
ALTER TABLE agent_runs DROP CONSTRAINT finished_has_patch;
ALTER TABLE agent_runs ADD CONSTRAINT finished_has_result CHECK (reason <> 'finished' OR patch_artifact_id IS NOT NULL OR output_file IS NOT NULL);
COMMENT ON COLUMN agent_runs.output_file IS 'The file that the agent had to write instead of a change. Its content is an artifact of the step';

-- +goose Down
ALTER TABLE agent_runs DROP CONSTRAINT finished_has_result;
-- NOT VALID, because the reviewers that finished stay, without a patch.
ALTER TABLE agent_runs ADD CONSTRAINT finished_has_patch CHECK (reason <> 'finished' OR patch_artifact_id IS NOT NULL) NOT VALID;
ALTER TABLE agent_runs DROP COLUMN output_file;
