-- A run that waits for a person: internal/pipeline/wait.go.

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
       coalesce((SELECT w.moved IS NOT NULL FROM run_waits w WHERE w.run_id = r.id AND w.kind NOT IN ('pause', 'takeover') ORDER BY w.number DESC LIMIT 1), false)::boolean AS moved
FROM steps s JOIN runs r ON r.id = s.run_id
WHERE s.id = $1;

-- name: LetRunWait :execrows
-- Without admitted_at it takes no place, and neither the time of the whole run nor
-- the look for lost runs counts.
UPDATE runs SET status = 'waiting', admitted_at = NULL, deadline = NULL WHERE id = $1 AND status = 'running';

-- name: CreateWait :exec
INSERT INTO run_waits (run_id, number, step_id, kind, questions, asked_by, reason)
SELECT @run_id::uuid, 1 + coalesce(max(w.number), 0), @step_id::uuid, @kind::text, @questions::integer[], sqlc.narg(asked_by)::uuid, sqlc.narg(reason)::text FROM run_waits w WHERE w.run_id = @run_id::uuid;

-- name: GetOpenWait :one
-- Of a run that waits for a person now. One that a person paused or took over has
-- no plan here.
SELECT w.number, w.kind, w.questions, w.since, w.step_id, r.work_item_id, i.repository_id, i.number AS item, i.version AS item_version, v.content AS plan,
       coalesce(w.reason, '')::text AS reason, coalesce(p.login, '')::text AS asked_by, w.asked_by AS asked_by_id
FROM run_waits w
JOIN runs r ON r.id = w.run_id
JOIN work_items i ON i.id = r.work_item_id
LEFT JOIN plan_versions v ON v.step_id = w.step_id AND w.kind NOT IN ('pause', 'takeover')
LEFT JOIN people p ON p.id = w.asked_by
WHERE w.run_id = $1 AND w.answered_at IS NULL AND r.status = 'waiting'
ORDER BY v.number DESC LIMIT 1;

-- name: AnswerWait :execrows
UPDATE run_waits SET answer = @answer::text, answered_by = @person_id::uuid, answered_at = now()
WHERE run_id = @run_id AND number = @number AND answered_at IS NULL;

-- name: QueueRunAgain :execrows
UPDATE runs SET status = 'queued' WHERE id = $1 AND status = 'waiting';

-- name: ListAnswers :many
-- In the order in which the run got them.
SELECT w.number, w.kind, w.answer::text AS answer, coalesce(w.moved, '')::text AS moved, (t.landed_at IS NOT NULL)::boolean AS handed
FROM run_waits w LEFT JOIN takeovers t ON t.run_id = w.run_id AND t.number = w.number
WHERE w.run_id = $1 AND w.answered_at IS NOT NULL ORDER BY w.number;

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

-- name: GetRunToHold :one
-- step_id is the newest step, if there is one.
SELECT r.status, r.work_item_id, w.repository_id, (coalesce(r.settings->>'pipeline', '') IN ('planner', 'rework'))::boolean AS plans,
       (SELECT s.id FROM steps s WHERE s.run_id = r.id ORDER BY s.started_at DESC, s.id DESC LIMIT 1) AS step_id
FROM runs r JOIN work_items w ON w.id = r.work_item_id
WHERE r.id = $1;

-- name: CreateHold :execrows
-- The first one counts, but a takeover counts more than a pause.
INSERT INTO run_holds (run_id, asked_by, reason, takeover) VALUES ($1, $2, $3, $4)
ON CONFLICT (run_id) DO UPDATE SET asked_by = EXCLUDED.asked_by, reason = EXCLUDED.reason, takeover = true, asked_at = now()
WHERE EXCLUDED.takeover AND NOT run_holds.takeover;

-- name: TakeHold :one
DELETE FROM run_holds WHERE run_id = $1 RETURNING asked_by, reason, takeover;

-- name: GetHold :one
SELECT h.asked_at, coalesce(h.reason, '')::text AS reason, p.login, h.asked_by, h.takeover FROM run_holds h JOIN people p ON p.id = h.asked_by WHERE h.run_id = $1;

-- name: ListHoldsToSignal :many
-- Again after a minute: a signal can get lost when a workflow continues as new.
UPDATE run_holds h SET signalled_at = now() FROM runs r
WHERE r.id = h.run_id AND r.status = 'running' AND (h.signalled_at IS NULL OR h.signalled_at < now() - interval '1 minute')
RETURNING h.run_id;

-- name: StopForHold :execrows
-- Tells the agent of a step to stop if a person wants a pause of its run. An
-- interrupt that a person asked for before counts more, and ends the run.
UPDATE agent_runs a SET interrupt_requested_at = now(), for_pause = true
FROM steps s
WHERE a.step_id = $1 AND s.id = a.step_id AND a.reason IS NULL AND a.interrupt_requested_at IS NULL
  AND EXISTS (SELECT FROM run_holds h WHERE h.run_id = s.run_id);

-- name: GetPausedStep :one
SELECT a.for_pause, coalesce(s.only_plan, false)::boolean AS only_plan FROM agent_runs a JOIN steps s ON s.id = a.step_id WHERE a.step_id = $1;

-- name: GetNewestWait :one
SELECT kind, answered_at, resumed_at FROM run_waits WHERE run_id = $1 ORDER BY number DESC LIMIT 1;

-- name: ListInterventions :many
-- What people did to a run while it went on, from the audit log.
SELECT e.occurred_at, e.type, coalesce(p.login, '')::text AS login, e.data, coalesce(s.name, '')::text AS step, coalesce(s.attempt, 0)::integer AS attempt
FROM events e LEFT JOIN people p ON p.id = e.person_id
LEFT JOIN steps s ON s.run_id = e.run_id AND s.id::text = e.data->>'step_id'
WHERE e.run_id = $1 AND e.person_id IS NOT NULL
  AND e.type IN ('run.steered', 'run.answered', 'run.interrupted', 'run.paused', 'run.resumed', 'run.stopped', 'run.taken_over', 'run.handed_back')
ORDER BY e.id LIMIT 500;

-- A run that a person takes over: internal/runcontrol/takeover.go.

-- name: LetQueuedRunWait :execrows
-- Its workflow sleeps already, so nothing has to stop.
UPDATE runs SET status = 'waiting', admitted_at = NULL, deadline = NULL WHERE id = $1 AND status = 'queued';

-- name: TurnIntoTakeover :execrows
-- The plan or the questions stay open: a run that comes back without a change of
-- the person asks for them again.
UPDATE run_waits SET kind = 'takeover', questions = '{}', asked_by = @asked_by::uuid, reason = sqlc.narg(reason)::text, since = now()
WHERE run_id = @run_id AND number = @number AND answered_at IS NULL;

-- name: CreateTakeover :exec
-- For the newest wait of the run.
INSERT INTO takeovers (run_id, number) SELECT w.run_id, max(w.number) FROM run_waits w WHERE w.run_id = $1 GROUP BY w.run_id;

-- name: LendItem :exec
-- The person of this transaction has the item while tada waits. It keeps its
-- release, unlike with TakeItem.
UPDATE work_items SET state = 'in_progress', taken_by = current_actor(), taken_at = now(), updated_at = now() WHERE id = $1;

-- name: ListTakeoversInEffect :many
-- The run began to wait for something else before its workflow saw the takeover.
SELECT h.run_id FROM run_holds h JOIN runs r ON r.id = h.run_id WHERE h.takeover AND r.status IN ('waiting', 'queued');

-- name: ListTakeoversToPrepare :many
-- Again after a minute, like ListHoldsToSignal.
UPDATE takeovers t SET signalled_at = now() FROM run_waits w, runs r
WHERE w.run_id = t.run_id AND w.number = t.number AND r.id = t.run_id AND r.status = 'waiting' AND w.answered_at IS NULL
  AND t.ready_at IS NULL AND (t.signalled_at IS NULL OR t.signalled_at < now() - interval '1 minute')
RETURNING t.run_id;

-- name: IsTakeoverToPrepare :one
SELECT EXISTS (SELECT FROM takeovers t JOIN run_waits w ON w.run_id = t.run_id AND w.number = t.number
    WHERE t.run_id = $1 AND t.ready_at IS NULL AND w.answered_at IS NULL)::boolean AS prepare;

-- name: SetTakeoverReady :exec
UPDATE takeovers t SET base_commit = @base_commit::text, tree = @tree::text, change = @change::bytea, ready_at = now()
WHERE t.run_id = @run_id AND t.ready_at IS NULL AND t.number = (SELECT max(l.number) FROM run_waits l WHERE l.run_id = @run_id);

-- name: GetTakeover :one
-- Of a run that a person has now.
SELECT t.number, (t.ready_at IS NOT NULL)::boolean AS ready, coalesce(t.base_commit, '')::text AS base_commit, coalesce(t.tree, '')::text AS tree, t.change,
       w.asked_by, coalesce(w.reason, '')::text AS reason, p.login, r.title, i.number AS item, coalesce(o.product_name, '')::text AS product
FROM takeovers t JOIN run_waits w ON w.run_id = t.run_id AND w.number = t.number JOIN people p ON p.id = w.asked_by
JOIN runs r ON r.id = t.run_id JOIN work_items i ON i.id = r.work_item_id JOIN repositories o ON o.id = i.repository_id
WHERE t.run_id = $1 AND w.answered_at IS NULL AND r.status = 'waiting';

-- name: HandBack :execrows
UPDATE takeovers SET handed = @handed::bytea, handed_tree = @handed_tree::text WHERE run_id = @run_id AND number = @number AND ready_at IS NOT NULL;

-- name: GetHandedBack :one
-- What came back with the newest wait. handed is NULL if a person gave the run
-- back without a word about its change.
SELECT t.tree, t.handed, coalesce(t.handed_tree, '')::text AS handed_tree, coalesce(w.answer, '')::text AS message
FROM takeovers t JOIN run_waits w ON w.run_id = t.run_id AND w.number = t.number
WHERE t.run_id = $1 ORDER BY t.number DESC LIMIT 1;

-- name: SetLanded :exec
UPDATE takeovers t SET landed_at = coalesce(t.landed_at, now())
WHERE t.run_id = @run_id AND t.number = (SELECT max(l.number) FROM takeovers l WHERE l.run_id = @run_id);

-- name: GetLastHolder :one
SELECT w.asked_by FROM run_waits w WHERE w.run_id = $1 AND w.kind = 'takeover' ORDER BY w.number DESC LIMIT 1;
