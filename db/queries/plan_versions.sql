-- name: AddPlanVersion :exec
-- Nothing if the last version has the same file. A step that has ended gets none.
-- Only one worker reads the plan of a step; another one would fail here, and try
-- again.
INSERT INTO plan_versions (step_id, number, sha256, content, problem)
SELECT s.id, 1 + coalesce(last.number, 0), @sha256, sqlc.narg(content), sqlc.narg(problem)
FROM steps s
LEFT JOIN LATERAL (SELECT v.number, v.sha256 FROM plan_versions v WHERE v.step_id = s.id ORDER BY v.number DESC LIMIT 1) last ON true
WHERE s.id = @step_id AND s.status = 'running' AND last.sha256 IS DISTINCT FROM @sha256;

-- name: CountPlanVersions :one
SELECT count(*) FROM plan_versions WHERE step_id = $1;

-- name: ListPlanVersions :many
SELECT number, seen_at, content, coalesce(problem, '')::text AS problem FROM plan_versions WHERE step_id = $1 ORDER BY number;

-- name: ListPlanAssumptions :many
SELECT text, first_version, last_version, seen_at FROM plan_assumptions WHERE step_id = $1 ORDER BY first_version, text;

-- name: GetEndingPlan :one
-- The plan with which an agent ended a run without a change.
SELECT v.content FROM steps s
JOIN agent_runs a ON a.step_id = s.id
JOIN plan_versions v ON v.step_id = s.id
WHERE s.run_id = @run_id AND a.ended_with = @ended_with::text
ORDER BY s.started_at DESC, v.number DESC LIMIT 1;

-- name: ListDraftsOfItem :many
-- What agents proposed during the work on the item of a run, and nobody has
-- decided about.
SELECT d.number FROM runs r
JOIN item_relations l ON l.other_id = r.work_item_id AND l.kind = 'discovered_from'
JOIN work_items d ON d.id = l.item_id
JOIN backlog_history h ON h.item_id = d.id AND h.field = 'created'
JOIN actors a ON a.id = h.actor_id
WHERE r.id = $1 AND d.state = 'draft' AND a.kind = 'run'
ORDER BY d.created_at, d.id;

-- name: SettleItem :execrows
-- When an agent ends its run without a change, while that run is still active. Not
-- if a person has taken the item.
UPDATE work_items w SET state = @state, decline_reason = sqlc.narg(decline_reason), updated_at = now()
FROM runs r
WHERE r.id = @run_id AND w.id = r.work_item_id AND w.state = 'in_progress'
  AND EXISTS (SELECT FROM actors a WHERE a.id = w.taken_by AND a.kind = 'tada');
