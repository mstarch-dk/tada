-- +goose Up
-- One row per run of the hello path (internal/hello).
CREATE TABLE hello_runs (
    workflow_id text PRIMARY KEY,
    greeting    text NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE hello_runs;
