-- The prepared row (TASK-30.2): internal/promotion/row.go makes it, and
-- internal/pipeline/row.go tests it.

-- name: CountOpenPulls :many
SELECT m.repository_id, count(*) AS open_pulls FROM promotions m JOIN repositories p ON p.id = m.repository_id
WHERE m.status = 'open' AND p.product_host = @product_host GROUP BY m.repository_id;

-- name: SetRowPlace :exec
INSERT INTO row_places (run_id, repository_id, position, state, reason, base_commit, base_tree, commit_hash, tree_hash)
VALUES (@run_id, @repository_id, @position, @state, @reason, sqlc.narg(base_commit), sqlc.narg(base_tree), sqlc.narg(commit_hash), sqlc.narg(tree_hash))
ON CONFLICT (run_id) DO UPDATE SET
    position = excluded.position, state = excluded.state, reason = excluded.reason,
    base_commit = excluded.base_commit, base_tree = excluded.base_tree, commit_hash = excluded.commit_hash, tree_hash = excluded.tree_hash,
    changed_at = CASE WHEN row_places.state = excluded.state AND row_places.tree_hash IS NOT DISTINCT FROM excluded.tree_hash THEN row_places.changed_at ELSE now() END;

-- name: LeaveRow :exec
-- The changes that have no place in the row any more.
DELETE FROM row_places WHERE repository_id = $1 AND run_id <> ALL (@staying::uuid[]);

-- name: ListRowChecks :many
-- What the gates said in a repository, the newest first.
SELECT c.run_id, c.base_tree, c.tree_hash, c.environment, c.status, c.reason, c.ended_at
FROM row_checks c JOIN runs r ON r.id = c.run_id JOIN work_items w ON w.id = r.work_item_id
WHERE w.repository_id = $1 AND c.status IN ('passed', 'refused', 'broken', 'error')
  AND (c.tree_hash = ANY (@trees::text[]) OR c.status = 'broken' AND c.base_tree = ANY (@trees::text[]))
ORDER BY c.id DESC;

-- name: ListRowPlacesToTest :many
-- Those that a pause does not hold back, the first of each row first. The tree
-- that a run delivered has its results from there, but the gates did not all pass
-- for that of a draft.
SELECT l.run_id, l.repository_id, p.product_host, p.product_name, l.base_commit::text AS base_commit, l.base_tree::text AS base_tree, l.commit_hash::text AS commit_hash, l.tree_hash::text AS tree_hash
FROM row_places l JOIN runs r ON r.id = l.run_id JOIN repositories p ON p.id = l.repository_id CROSS JOIN run_controls c
WHERE l.tree_hash IS NOT NULL AND (l.tree_hash IS DISTINCT FROM r.staging_tree OR r.end_kind IS NOT DISTINCT FROM 'draft') AND p.paused_at IS NULL AND c.paused_at IS NULL
ORDER BY l.position, l.changed_at, l.run_id;

-- name: CreateRowCheck :one
-- Nothing if another check runs.
INSERT INTO row_checks (run_id, number, base_commit, base_tree, commit_hash, tree_hash, image, environment)
SELECT @run_id::uuid, 1 + coalesce(max(number), 0), @base_commit, @base_tree, @commit_hash, @tree_hash, @image, @environment
FROM row_checks WHERE run_id = @run_id::uuid
ON CONFLICT DO NOTHING
RETURNING id;

-- name: GetRunningRowCheck :one
SELECT id, started_at FROM row_checks WHERE status = 'running';

-- name: GetRowCheck :one
SELECT * FROM row_checks WHERE id = $1;

-- name: IsRowCheckWanted :one
-- Not if the row has changed, or somebody paused the repository or everything.
SELECT EXISTS (
    SELECT FROM row_checks c JOIN row_places l ON l.run_id = c.run_id AND l.base_tree = c.base_tree AND l.tree_hash = c.tree_hash
    JOIN repositories p ON p.id = l.repository_id CROSS JOIN run_controls k
    WHERE c.id = $1 AND c.status = 'running' AND p.paused_at IS NULL AND k.paused_at IS NULL);

-- name: EndRowCheck :execrows
UPDATE row_checks SET status = $2, reason = $3, ended_at = now() WHERE id = $1 AND status = 'running';

-- name: CreateRowStep :exec
-- A step of a run that has ended with a change. It never gets another one.
INSERT INTO steps (run_id, name, attempt)
SELECT r.id, @name, c.number FROM row_checks c JOIN runs r ON r.id = c.run_id
WHERE c.id = @id AND c.status = 'running' AND r.status = 'succeeded' AND @name::text IN ('row-baseline', 'row-gates')
ON CONFLICT (run_id, name, attempt) DO NOTHING;

-- name: EndRowSteps :exec
-- Those that the gates did not end themselves. Then agentrun.Sweep removes their sandboxes.
UPDATE steps s SET status = 'stopped', end_reason = @reason::text, ended_at = now()
FROM row_checks c WHERE c.id = @id AND s.run_id = c.run_id AND s.attempt = c.number AND s.name IN ('row-baseline', 'row-gates') AND s.status = 'running';

-- name: FindPlanOfRun :one
-- The step with the last plan of an agent in a run.
SELECT a.step_id, a.schema_version FROM artifacts a JOIN steps s ON s.id = a.step_id
WHERE s.run_id = $1 AND a.type = 'plan' ORDER BY a.created_at DESC, a.id DESC LIMIT 1;

-- name: ListRow :many
-- For tada status.
SELECT l.run_id, l.position, l.state, l.reason, p.staging_name, w.number AS item,
       coalesce((SELECT m.pull_request_number FROM promotions m WHERE m.run_id = l.run_id AND m.status = 'open'), 0)::integer AS pull_request
FROM row_places l JOIN runs r ON r.id = l.run_id JOIN work_items w ON w.id = r.work_item_id JOIN repositories p ON p.id = l.repository_id
ORDER BY p.staging_name, l.position;
