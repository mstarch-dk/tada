-- A review of a change that waits for a decision (TASK-21.39): another run on the
-- same item, which begins with that change. internal/pipeline starts it, and
-- internal/runcontrol replaces the change that it began with.

-- name: GetReviewRound :one
SELECT d.*, p.login, coalesce(r.status, '')::text AS before_status FROM review_rounds d JOIN people p ON p.id = d.asked_by LEFT JOIN runs r ON r.id = d.of_run_id
WHERE d.run_id = $1;

-- name: ListRoundsOf :many
-- The rounds that began with the change of a run, the first one first. At most one
-- of them has delivered a change.
SELECT d.run_id, d.number, d.assistant, d.created_at, (d.replaced_at IS NOT NULL)::boolean AS replaced, p.login, r.status, coalesce(r.end_reason, '')::text AS end_reason
FROM review_rounds d JOIN runs r ON r.id = d.run_id JOIN people p ON p.id = d.asked_by
WHERE d.of_run_id = @of_run_id::uuid ORDER BY d.number;

-- name: CountRounds :one
-- Of one change, also those that failed. first_run_id is the run itself, if that was no round.
SELECT first.id::uuid AS first_run_id, (SELECT count(*) FROM review_rounds d WHERE d.first_run_id = first.id)::integer AS rounds
FROM (SELECT coalesce((SELECT d.first_run_id FROM review_rounds d WHERE d.run_id = @run_id::uuid), @run_id::uuid) AS id) first;

-- name: CreateRoundRun :exec
-- As the run before it, for the person who asked, with the limits of now. A review
-- is always due in it.
INSERT INTO runs (id, work_item_id, title, body, backlog, started_by, settings, mode, reads_elsewhere, work_type, review_policy, review_from, cost_limit_microeuro, step_limit, try_seconds, quiet_seconds)
SELECT @id, r.work_item_id, r.title, r.body, r.backlog, @started_by, @settings, r.mode, r.reads_elsewhere OR @reads_elsewhere::boolean, r.work_type, 'always', 'asked', c.run_cost_microeuro, c.step_limit, c.try_seconds, c.quiet_seconds
FROM runs r, run_controls c WHERE r.id = @of_run_id;

-- name: CreateReviewRound :exec
INSERT INTO review_rounds (run_id, of_run_id, first_run_id, number, head_commit, asked_by, assistant)
SELECT @run_id, r.id, @first_run_id, @number, r.staging_commit, @asked_by, nullif(@assistant::text, '')
FROM runs r WHERE r.id = @of_run_id;

-- name: GetWorkingRound :one
-- The round that works on the change of a run, if there is one.
SELECT d.run_id FROM review_rounds d JOIN runs r ON r.id = d.run_id WHERE d.of_run_id = @of_run_id::uuid AND r.ended_at IS NULL;

-- name: LockChangeOfRound :one
-- Nobody decides about the change that a round began with while the round ends.
SELECT d.of_run_id::uuid AS of_run_id, (o.withdrawn_at IS NULL AND NOT EXISTS (SELECT FROM approvals a WHERE a.run_id = o.id))::boolean AS undecided
FROM review_rounds d JOIN runs o ON o.id = d.of_run_id WHERE d.run_id = $1 FOR UPDATE OF o;

-- name: ReplaceByRound :exec
WITH replaced AS (UPDATE review_rounds SET replaced_at = now() WHERE run_id = @run_id RETURNING of_run_id)
UPDATE runs SET withdrawn_at = now(), withdrawn_reason = @reason::text FROM replaced WHERE id = replaced.of_run_id AND withdrawn_at IS NULL;

-- name: CarryNote :exec
-- The closing note of the agent belongs to the change, so the round has it too: the
-- newest one of the run before, which is that of the agent that made the change.
INSERT INTO run_notes (step_id, run_id, item_id, done, decided, not_checked)
SELECT @step_id, @run_id, n.item_id, n.done, n.decided, n.not_checked FROM run_notes n JOIN steps s ON s.id = n.step_id
WHERE n.run_id = @of_run_id AND n.hidden_at IS NULL AND s.status = 'succeeded' ORDER BY s.started_at DESC LIMIT 1
ON CONFLICT (step_id) DO NOTHING;

-- name: GetRunOfRound :one
-- What a round takes from the run before it.
SELECT r.base_commit, r.staging_commit, r.staging_tree, coalesce(r.work_type, '')::text AS work_type, r.settings,
       EXISTS (SELECT FROM pull_followups f WHERE f.run_id = r.id)::boolean AS is_followup, w.repository_id, p.data_level, p.real_model_in_work
FROM runs r JOIN work_items w ON w.id = r.work_item_id JOIN repositories p ON p.id = w.repository_id WHERE r.id = $1;
