-- Work of a model on the backlog itself, outside of runs: internal/planning.

-- name: CreatePlanningWork :one
INSERT INTO planning_work (repository_id, item_id, kind, cost_limit_microeuro) VALUES (@repository_id, sqlc.narg(item_id), @kind, @cost_limit_microeuro)
RETURNING id;

-- name: EndPlanningWork :exec
UPDATE planning_work SET ended_at = now() WHERE id = $1 AND ended_at IS NULL;

-- name: GetPlanningRoom :one
-- What decides whether a model may be asked now, before anything is sent.
-- model-gateway decides again with LockPlanningForModelCall.
SELECT p.data_level, (coalesce(p.start_settings->>'gateway_mode', 'live') = 'fake')::boolean AS made_up,
       coalesce(c.paused_reason, p.paused_reason, '')::text AS paused, (c.paused_at IS NOT NULL OR p.paused_at IS NOT NULL)::boolean AS is_paused,
       c.planning_cost_microeuro, c.day_cost_microeuro
FROM repositories p, run_controls c
WHERE p.id = $1;

-- name: GetSpentByPlanning :one
-- In 24 hours, as GetUse. Calls that still run count with their highest cost.
SELECT coalesce(sum(cost_microeuro), 0)::bigint AS microeuro FROM model_calls
WHERE planning_id IS NOT NULL AND started_at > now() - interval '24 hours' AND provider NOT IN ('fake', 'replay');

-- name: GetCostOfPlanning :one
-- Of one piece of work, also with a made-up model.
SELECT coalesce(sum(cost_microeuro), 0)::bigint AS microeuro FROM model_calls WHERE planning_id = @planning_id::uuid;

-- name: GetPlanningCostOfItem :one
SELECT coalesce(sum(c.cost_microeuro), 0)::bigint AS microeuro
FROM model_calls c JOIN planning_work w ON w.id = c.planning_id
WHERE w.item_id = @item_id::uuid;

-- name: AskForCriteria :exec
INSERT INTO criteria_questions (planning_id, person_id, given) VALUES (@planning_id, @person_id, @given);

-- name: GetCriteriaQuestion :one
-- Only the person who asked can read it.
SELECT q.ended_at, q.taken_at, q.answer, q.problem FROM criteria_questions q WHERE q.planning_id = @planning_id AND q.person_id = @person_id;

-- name: TakeCriteriaQuestion :one
-- Each question goes to one worker, the oldest first.
UPDATE criteria_questions q SET taken_at = now()
FROM planning_work w
WHERE w.id = q.planning_id AND q.planning_id = (
    SELECT n.planning_id FROM criteria_questions n WHERE n.taken_at IS NULL AND n.ended_at IS NULL ORDER BY n.asked_at LIMIT 1 FOR UPDATE SKIP LOCKED)
RETURNING q.planning_id, q.given, w.repository_id;

-- name: EndCriteriaQuestion :execrows
UPDATE criteria_questions SET ended_at = now(), answer = sqlc.narg(answer), problem = sqlc.narg(problem) WHERE planning_id = @planning_id AND ended_at IS NULL;

-- name: EndLeftCriteriaQuestions :exec
-- Of a worker that died, and those that no worker took in time.
WITH ended AS (
    UPDATE criteria_questions SET ended_at = now(), problem = 'tada did not get to it in time. Ask again'
    WHERE ended_at IS NULL AND coalesce(taken_at, asked_at) < now() - make_interval(secs => @seconds::integer)
    RETURNING planning_id
)
UPDATE planning_work SET ended_at = now() WHERE ended_at IS NULL AND id IN (SELECT planning_id FROM ended);

-- name: DeleteOldCriteriaQuestions :exec
-- The texts go after a day. What they cost stays in planning_work.
DELETE FROM criteria_questions WHERE asked_at < now() - interval '1 day' AND ended_at IS NOT NULL;

-- name: TiePlanningToItem :execrows
-- For a question that was asked before its item was stored. Only who asked can
-- do it, and only once.
UPDATE planning_work w SET item_id = i.id
FROM criteria_questions q, work_items i
WHERE w.id = ANY (@ids::uuid[]) AND q.planning_id = w.id AND q.person_id = @person_id AND w.item_id IS NULL
  AND i.id = @item_id AND i.repository_id = w.repository_id;
