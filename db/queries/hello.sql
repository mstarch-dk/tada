-- name: SaveHelloRun :exec
-- Keeps the existing row, because Temporal may run the activity again.
INSERT INTO hello_runs (workflow_id, greeting) VALUES ($1, $2)
ON CONFLICT (workflow_id) DO NOTHING;

-- name: GetHelloRun :one
SELECT * FROM hello_runs WHERE workflow_id = $1;
