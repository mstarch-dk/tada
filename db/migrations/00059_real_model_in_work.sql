-- In which repositories the general pipeline may use a real model (TASK-21.35).

-- +goose Up
ALTER TABLE repositories
    ADD COLUMN real_model_in_work boolean NOT NULL DEFAULT false,
    ADD COLUMN real_model_set_by text,
    ADD COLUMN real_model_set_at timestamptz,
    ADD COLUMN real_model_reason text,
    ADD CONSTRAINT real_model_is_explained CHECK (
        NOT real_model_in_work
        OR (real_model_set_by IS NOT NULL AND real_model_set_at IS NOT NULL AND real_model_reason IS NOT NULL)
    );
COMMENT ON COLUMN repositories.real_model_in_work IS 'The owner lets a real model work here in the pipeline work. The data level counts as well';
GRANT UPDATE (real_model_in_work, real_model_set_by, real_model_set_at, real_model_reason) ON repositories TO tada_api;

-- +goose Down
ALTER TABLE repositories DROP COLUMN real_model_in_work, DROP COLUMN real_model_set_by, DROP COLUMN real_model_set_at, DROP COLUMN real_model_reason;
