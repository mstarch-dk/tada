-- Only a superuser may create this extension, and migrations have no such role:
-- the administrator's script deploy/helm/tada-deps/charts/postgres/files/roles.sh
-- has created it before. For a database that has this migration already, the
-- change of TASK-5 makes no difference.

-- +goose Up
CREATE EXTENSION IF NOT EXISTS vector;

-- +goose Down
-- It belongs to the administrator, and stays.
SELECT 1;
