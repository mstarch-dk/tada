-- The owner sets the model of each role once (TASK-21.30, ADR-0043). start_settings
-- keeps its field for the model, so that an older service still works, but nothing
-- reads it any more.

-- +goose Up
CREATE TABLE role_models (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    repository_id uuid REFERENCES repositories, -- NULL: for every repository without a line of its own
    role          text NOT NULL CHECK (role <> ''),
    model         text NOT NULL CHECK (model <> ''), -- the name at model-gateway
    set_by        uuid REFERENCES people, -- NULL: from start_settings, by this migration
    set_at        timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT one_model_of_a_role UNIQUE NULLS NOT DISTINCT (repository_id, role)
);
COMMENT ON TABLE role_models IS 'The model of each role of agents, for one repository or for all. A run copies them when it is made';

INSERT INTO role_models (repository_id, role, model)
SELECT id, 'implementer', start_settings->>'model' FROM repositories WHERE start_settings->>'model' <> '';

-- +goose Down
DROP TABLE role_models;
