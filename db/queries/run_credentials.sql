-- name: GetRunForCredentials :one
-- What decides whether a step may get credentials, and for what.
SELECT (r.status = 'running' AND s.status = 'running')::boolean AS active, r.base_commit, p.staging_name
FROM steps s
JOIN runs r ON r.id = s.run_id
JOIN work_items w ON w.id = r.work_item_id
JOIN repositories p ON p.id = w.repository_id
WHERE s.id = @step_id AND r.id = @run_id;

-- name: ListRunsForCredentials :many
-- A run that waits for a person has no sandbox, so it is not active here.
SELECT r.id, (r.status = 'running')::boolean AS active, p.staging_name
FROM runs r
JOIN work_items w ON w.id = r.work_item_id
JOIN repositories p ON p.id = w.repository_id
WHERE r.id = ANY(@run_ids::uuid[]);
