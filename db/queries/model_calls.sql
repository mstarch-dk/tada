-- name: LockRunForModelCall :one
-- What decides whether a step may call a model. The lock makes the calls of one
-- run wait for each other, so that two cannot spend the same rest of a budget.
SELECT (r.status = 'running' AND s.status = 'running')::boolean AS active, r.cost_limit_microeuro,
       -- The level of now. A question about a failed run is in a repository of its
       -- own (failures.sql), so the one that it is about decides.
       coalesce((SELECT about.data_level FROM failure_checks f
                 JOIN runs failed ON failed.id = f.run_id
                 JOIN work_items i ON i.id = failed.work_item_id
                 JOIN repositories about ON about.id = i.repository_id
                 WHERE f.question_run_id = r.id), p.data_level)::text AS data_level,
       -- The lower one counts, so the budget of a step cannot raise a limit.
       least(r.step_limit, s.call_limit)::integer AS step_limit, least(r.cost_limit_microeuro, s.cost_limit_microeuro)::bigint AS step_cost_limit_microeuro
FROM steps s
JOIN runs r ON r.id = s.run_id
JOIN work_items w ON w.id = r.work_item_id
JOIN repositories p ON p.id = w.repository_id
WHERE s.id = @step_id AND r.id = @run_id
FOR NO KEY UPDATE OF r;

-- name: GetSpentByRun :one
-- Calls that still run count with their highest possible cost.
SELECT coalesce(sum(c.cost_microeuro), 0)::bigint AS microeuro,
       coalesce(sum(c.cost_microeuro) FILTER (WHERE c.step_id = @step_id), 0)::bigint AS microeuro_of_step,
       count(*) FILTER (WHERE c.step_id = @step_id AND c.status <> 'refused') AS calls_of_step
FROM model_calls c
JOIN steps s ON s.id = c.step_id
WHERE s.run_id = @run_id;

-- name: LockPlanning :exec
-- The calls for planning wait for each other until the end of the transaction,
-- so that two cannot spend the same rest of the budget.
SELECT pg_advisory_xact_lock(hashtext('planning_work'));

-- name: GetPlanningForModelCall :one
SELECT (w.ended_at IS NULL)::boolean AS active, w.kind, w.item_id, w.cost_limit_microeuro, p.data_level,
       (c.paused_at IS NOT NULL OR p.paused_at IS NOT NULL)::boolean AS paused, c.planning_cost_microeuro, c.day_cost_microeuro,
       (SELECT coalesce(sum(m.cost_microeuro), 0) FROM model_calls m WHERE m.planning_id = w.id)::bigint AS spent_microeuro
FROM planning_work w JOIN repositories p ON p.id = w.repository_id, run_controls c
WHERE w.id = @id;

-- name: CreateModelCall :one
INSERT INTO model_calls (step_id, planning_id, provider, endpoint, model, model_version, status, error, cost_microeuro, settings, stop_reason, ended_at)
VALUES (sqlc.narg(step_id), sqlc.narg(planning_id), @provider, @endpoint, @model, @model_version, @status, @error, @cost_microeuro, @settings, @stop_reason,
        CASE WHEN @status <> 'pending' THEN now() END)
RETURNING id;

-- name: FinishModelCall :execrows
UPDATE model_calls
SET status = $2, error = $3, retries = $4, input_tokens = $5, output_tokens = $6, cache_read_tokens = $7,
    cache_write_tokens = $8, cost_microeuro = $9, stop_reason = $10, ended_at = now()
WHERE id = $1 AND status = 'pending';

-- name: CreateRecordedActivity :exec
INSERT INTO recorded_activities (step_id, model_call_id, kind, object_key, sha256, size_bytes, match_sha256)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: GetRecordedAnswer :one
-- The answer to a request in an earlier run of the same repository. If the run
-- asked the same twice, it went on with the last answer.
SELECT answer.object_key, answer.sha256
FROM recorded_activities request
JOIN recorded_activities answer ON answer.model_call_id = request.model_call_id AND answer.kind = 'model_response'
JOIN model_calls c ON c.id = request.model_call_id AND c.status = 'succeeded'
JOIN steps s ON s.id = request.step_id
JOIN runs r ON r.id = s.run_id
JOIN work_items w ON w.id = r.work_item_id
WHERE r.id = @recorded_run_id AND request.match_sha256 = @match_sha256::text
  AND w.repository_id = (
      SELECT own_item.repository_id FROM runs own JOIN work_items own_item ON own_item.id = own.work_item_id WHERE own.id = @run_id)
ORDER BY c.started_at DESC, c.id DESC
LIMIT 1;
