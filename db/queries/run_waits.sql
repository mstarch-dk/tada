-- A run that waits for a person: internal/bugfix/wait.go.

-- name: FixOnlyPlan :one
-- Whether the agent of a step only plans. It stays the same when the step is
-- tried again, also if somebody changes runs.mode meanwhile. may: nothing of the
-- change exists yet. Once a person has said yes to a plan, the agent works.
UPDATE steps s SET only_plan = coalesce(s.only_plan, @may::boolean AND coalesce(r.mode IN ('plan', 'manual'), false)
    AND NOT EXISTS (SELECT FROM run_waits w WHERE w.run_id = r.id AND w.kind = 'plan' AND w.answered_at IS NOT NULL))
FROM runs r WHERE s.id = @id AND r.id = s.run_id
RETURNING s.only_plan::boolean AS only_plan;

-- name: GetWaitingPoint :one
-- What decides whether a run waits after a step.
SELECT coalesce(r.mode, '')::text AS mode, coalesce(s.only_plan, false)::boolean AS only_plan,
       EXISTS (SELECT FROM run_waits w WHERE w.step_id = s.id)::boolean AS waited,
       coalesce((SELECT w.moved IS NOT NULL FROM run_waits w WHERE w.run_id = r.id ORDER BY w.number DESC LIMIT 1), false)::boolean AS moved
FROM steps s JOIN runs r ON r.id = s.run_id
WHERE s.id = $1;

-- name: LetRunWait :execrows
-- Without admitted_at it takes no place, and neither the time of the whole run nor
-- the look for lost runs counts.
UPDATE runs SET status = 'waiting', admitted_at = NULL, deadline = NULL WHERE id = $1 AND status = 'running';

-- name: CreateWait :exec
INSERT INTO run_waits (run_id, number, step_id, kind, questions)
SELECT @run_id::uuid, 1 + coalesce(max(w.number), 0), @step_id::uuid, @kind::text, @questions::integer[] FROM run_waits w WHERE w.run_id = @run_id::uuid;

-- name: GetOpenWait :one
-- Of a run that waits for a person now.
SELECT w.number, w.kind, w.questions, w.since, w.step_id, r.work_item_id, i.repository_id, i.number AS item, i.version AS item_version, v.content AS plan
FROM run_waits w
JOIN runs r ON r.id = w.run_id
JOIN work_items i ON i.id = r.work_item_id
JOIN plan_versions v ON v.step_id = w.step_id
WHERE w.run_id = $1 AND w.answered_at IS NULL AND r.status = 'waiting'
ORDER BY v.number DESC LIMIT 1;

-- name: AnswerWait :execrows
UPDATE run_waits SET answer = @answer::text, answered_by = @person_id::uuid, answered_at = now()
WHERE run_id = @run_id AND number = @number AND answered_at IS NULL;

-- name: QueueRunAgain :execrows
UPDATE runs SET status = 'queued' WHERE id = $1 AND status = 'waiting';

-- name: ListAnswers :many
-- In the order in which the run got them.
SELECT number, kind, answer::text AS answer, coalesce(moved, '')::text AS moved FROM run_waits WHERE run_id = $1 AND answered_at IS NOT NULL ORDER BY number;

-- name: SetBase :one
-- The first call decides, so that a repeated one uses the same commit.
UPDATE runs r SET base_commit = CASE WHEN r.base_commit = @before::text THEN @base_commit::text ELSE r.base_commit END
WHERE r.id = @id AND r.status = 'running'
RETURNING r.base_commit;

-- name: SetMoved :exec
UPDATE run_waits w SET moved = @moved::text
WHERE w.run_id = @run_id AND w.number = (SELECT max(l.number) FROM run_waits l WHERE l.run_id = @run_id);

-- name: SetResumed :exec
UPDATE run_waits SET resumed_at = now() WHERE run_id = $1 AND resumed_at IS NULL;

-- name: FindWaitingRun :one
SELECT id FROM runs WHERE work_item_id = $1 AND status = 'waiting';

-- name: ListAskingRuns :many
SELECT r.id, p.staging_name, i.number AS item, i.version AS item_version, r.title, coalesce(r.mode, '')::text AS mode, w.kind, w.since
FROM run_waits w JOIN runs r ON r.id = w.run_id JOIN work_items i ON i.id = r.work_item_id JOIN repositories p ON p.id = i.repository_id
WHERE r.status = 'waiting' AND w.answered_at IS NULL
ORDER BY w.since, r.id;

-- name: WaitsForPlan :one
-- Whether the run waits for a yes to its plan now.
SELECT EXISTS (SELECT FROM run_waits w JOIN runs r ON r.id = w.run_id
    WHERE w.run_id = $1 AND w.kind = 'plan' AND w.answered_at IS NULL AND r.status = 'waiting')::boolean AS waits;
