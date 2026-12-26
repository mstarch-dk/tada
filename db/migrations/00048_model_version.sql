-- Which version of a model answered (TASK-48.3). At some providers the model
-- behind a name changes, and the name in their answers stays the same.

-- +goose Up
ALTER TABLE model_calls ADD COLUMN model_version text NOT NULL DEFAULT '' CHECK (char_length(model_version) <= 200);
COMMENT ON COLUMN model_calls.model_version IS 'As the provider names it in its catalog when the call begins. Empty: it does not say, or tada could not ask';

-- +goose Down
ALTER TABLE model_calls DROP COLUMN model_version;
