-- name: LockRunForModelCall :one
-- What decides whether a step may call a model. The lock makes the calls of one
-- run wait for each other, so that two cannot spend the same rest of a budget.
SELECT (r.status = 'running' AND s.status = 'running')::boolean AS active, r.cost_limit_microeuro, p.data_level
FROM steps s
JOIN runs r ON r.id = s.run_id
JOIN work_items w ON w.id = r.work_item_id
JOIN repositories p ON p.id = w.repository_id
WHERE s.id = @step_id AND r.id = @run_id
FOR NO KEY UPDATE OF r;

-- name: GetSpentByRun :one
-- Calls that still run count with their highest possible cost.
SELECT coalesce(sum(c.cost_microeuro), 0)::bigint
FROM model_calls c
JOIN steps s ON s.id = c.step_id
WHERE s.run_id = $1;

-- name: CreateModelCall :one
INSERT INTO model_calls (step_id, provider, endpoint, model, status, error, cost_microeuro, settings, ended_at)
VALUES (@step_id, @provider, @endpoint, @model, @status, @error, @cost_microeuro, @settings,
        CASE WHEN @status <> 'pending' THEN now() END)
RETURNING id;

-- name: FinishModelCall :execrows
UPDATE model_calls
SET status = $2, error = $3, retries = $4, input_tokens = $5, output_tokens = $6, cache_read_tokens = $7,
    cache_write_tokens = $8, cost_microeuro = $9, ended_at = now()
WHERE id = $1 AND status = 'pending';
