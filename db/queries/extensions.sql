-- name: GetExtensionVersion :one
-- Returns the installed version of a Postgres extension, such as vector.
SELECT extversion FROM pg_catalog.pg_extension WHERE extname = $1;
