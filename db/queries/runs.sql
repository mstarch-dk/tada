-- name: GetRepositoryByName :one
SELECT id, data_level FROM repositories WHERE staging_name = $1;

-- name: CreateWorkItem :one
INSERT INTO work_items (repository_id, type, title, body, source_url, created_by)
VALUES ($1, 'bug_fix', $2, $3, $4, $5)
RETURNING id;

-- name: LockWorkItem :one
SELECT w.state, w.title, w.body, w.repository_id, r.staging_name, r.data_level
FROM work_items w
JOIN repositories r ON r.id = w.repository_id
WHERE w.id = $1
FOR UPDATE OF w;

-- name: SetWorkItemState :exec
UPDATE work_items SET state = $2, updated_at = now() WHERE id = $1;

-- name: CreateRun :exec
-- With the limits of now, which the run then keeps.
INSERT INTO runs (id, work_item_id, title, body, started_by, settings, cost_limit_microeuro, step_limit, try_seconds, quiet_seconds)
SELECT @id, @work_item_id, @title, @body, @started_by, @settings, c.run_cost_microeuro, c.step_limit, c.try_seconds, c.quiet_seconds
FROM run_controls c;

-- name: GetRun :one
SELECT r.status, r.title, r.body, r.base_commit, r.settings, r.end_reason, r.created_at, r.ended_at, r.staging_commit, r.staging_tree,
       r.step_limit, r.try_seconds, r.quiet_seconds, r.deadline,
       r.work_item_id, w.state AS work_item_state, w.source_url, p.staging_name, p.product_name, p.data_level,
       (SELECT coalesce(sum(c.cost_microeuro), 0)::bigint FROM model_calls c JOIN steps s ON s.id = c.step_id WHERE s.run_id = r.id) AS cost_microeuro
FROM runs r
JOIN work_items w ON w.id = r.work_item_id
JOIN repositories p ON p.id = w.repository_id
WHERE r.id = $1;

-- name: ListSteps :many
SELECT id, name, attempt, status, end_reason, started_at, ended_at FROM steps WHERE run_id = $1 ORDER BY started_at, id;

-- name: ListRunsToBegin :many
-- Runs that may begin and whose workflow perhaps did not start.
SELECT id FROM runs WHERE status = 'queued' AND admitted_at < now() - interval '10 seconds' ORDER BY admitted_at LIMIT 100;

-- name: BeginRun :one
-- Finds nothing if the run has ended or still waits. The commit is fixed with the first step.
UPDATE runs r SET status = 'running',
    base_commit = CASE WHEN EXISTS (SELECT FROM steps s WHERE s.run_id = r.id) THEN r.base_commit ELSE @base_commit::text END
WHERE r.id = @id AND r.ended_at IS NULL AND r.admitted_at IS NOT NULL
RETURNING r.base_commit;

-- name: IsRunActive :one
SELECT (ended_at IS NULL)::boolean FROM runs WHERE id = $1;

-- name: CreateStep :exec
-- A run that has ended gets no new step.
INSERT INTO steps (run_id, name, attempt)
SELECT r.id, @name, @attempt FROM runs r WHERE r.id = @run_id AND r.status = 'running'
ON CONFLICT (run_id, name, attempt) DO NOTHING;

-- name: FindStep :one
SELECT id, status, end_reason FROM steps WHERE run_id = $1 AND name = $2 AND attempt = $3;

-- name: SetStaging :exec
UPDATE runs SET staging_commit = $2, staging_tree = $3 WHERE id = $1 AND ended_at IS NULL;

-- name: EndRun :execrows
UPDATE runs SET status = $2, end_reason = $3, ended_at = now() WHERE id = $1 AND ended_at IS NULL;

-- name: EndStepsOfRun :exec
UPDATE steps SET status = 'stopped', end_reason = 'the run has ended', ended_at = now() WHERE run_id = $1 AND status = 'running';

-- name: ReleaseWorkItem :exec
-- After a run that did not reach staging, a person decides about the item. Not
-- if it has a newer run, which can be when this is repeated.
UPDATE work_items w SET state = 'needs_person', updated_at = now()
FROM runs r
WHERE r.id = $1 AND w.id = r.work_item_id AND w.state = 'in_progress' AND r.status IN ('failed', 'stopped')
  AND NOT EXISTS (SELECT FROM runs newer WHERE newer.work_item_id = w.id AND newer.created_at > r.created_at);
