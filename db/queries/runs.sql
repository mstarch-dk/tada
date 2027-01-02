-- name: GetRepositoryByName :one
SELECT id, data_level, real_model_in_work FROM repositories WHERE staging_name = $1;

-- name: CreateWorkItem :one
INSERT INTO work_items (repository_id, type, title, body, source_url, created_by)
VALUES ($1, 'bug', $2, $3, $4, $5)
RETURNING id;

-- name: LockWorkItem :one
SELECT w.state, w.title, w.body, w.for_person, w.repository_id, r.staging_name, r.data_level, r.real_model_in_work
FROM work_items w
JOIN repositories r ON r.id = w.repository_id
WHERE w.id = $1
FOR UPDATE OF w;

-- name: StartWorkItem :exec
-- From here on tada has taken it, and no person can.
UPDATE work_items SET state = 'in_progress', taken_by = actor_id('tada', NULL, NULL, NULL), taken_at = now(), updated_at = now() WHERE id = $1;

-- name: CreateRun :exec
-- With the limits of now, which the run then keeps.
INSERT INTO runs (id, work_item_id, title, body, backlog, started_by, settings, mode, reads_elsewhere, work_type, review_policy, review_from, cost_limit_microeuro, step_limit, try_seconds, quiet_seconds)
SELECT @id, @work_item_id, @title, @body, @backlog, @started_by, @settings, sqlc.narg(mode), @reads_elsewhere, sqlc.narg(work_type), sqlc.narg(review_policy), sqlc.narg(review_from), c.run_cost_microeuro, c.step_limit, c.try_seconds, c.quiet_seconds
FROM run_controls c;

-- name: GetRun :one
SELECT r.status, r.title, r.body, r.backlog, r.base_commit, r.settings, r.end_reason, r.created_at, r.ended_at, r.staging_commit, r.staging_tree,
       r.step_limit, r.try_seconds, r.quiet_seconds, r.deadline, r.pull_packages, coalesce(r.mode, '')::text AS mode, coalesce(r.review_policy, '')::text AS review_policy, coalesce(r.review_from, '')::text AS review_from, r.without_approval, coalesce(r.work_type, '')::text AS work_type, r.reads_elsewhere,
       r.work_item_id, w.state AS work_item_state, w.number AS item_number, w.version AS item_version, w.source_url, p.staging_name, p.product_host, p.product_name, p.data_level,
       (SELECT coalesce(sum(c.cost_microeuro), 0)::bigint FROM model_calls c JOIN steps s ON s.id = c.step_id WHERE s.run_id = r.id) AS cost_microeuro
FROM runs r
JOIN work_items w ON w.id = r.work_item_id
JOIN repositories p ON p.id = w.repository_id
WHERE r.id = $1;

-- name: GetFateOfChange :one
-- What became of the change is as in ListRuns (overview.sql).
SELECT (CASE
           WHEN r.staging_tree IS NULL OR r.status <> 'succeeded' THEN ''
           WHEN promotion.status = 'merged' THEN 'merged'
           WHEN a.decision = 'rejected' THEN 'rejected'
           WHEN r.withdrawn_at IS NOT NULL AND EXISTS (SELECT FROM review_rounds d WHERE d.of_run_id = r.id AND d.replaced_at IS NOT NULL) THEN 'replaced'
           WHEN r.withdrawn_at IS NOT NULL THEN 'withdrawn'
           WHEN promotion.status IS NOT NULL THEN promotion.status
           WHEN a.decision = 'approved' THEN 'approved'
           ELSE 'undecided' END)::text AS change,
       coalesce(promotion.pull_request_number, 0)::integer AS pull_request_number,
       coalesce(r.withdrawn_reason, '')::text AS withdrawn_reason
FROM runs r
LEFT JOIN approvals a ON a.run_id = r.id AND a.tree_hash = r.staging_tree
LEFT JOIN LATERAL (SELECT m.status, m.pull_request_number FROM promotions m WHERE m.run_id = r.id ORDER BY m.created_at DESC, m.id DESC LIMIT 1) promotion ON true
WHERE r.id = $1;

-- name: ListSteps :many
SELECT id, name, attempt, status, end_reason, started_at, ended_at FROM steps WHERE run_id = $1 ORDER BY started_at, id;

-- name: ListRunsToBegin :many
-- Runs that may begin or go on and whose workflow perhaps does not know, and runs
-- that ended while their workflow waited for an answer.
SELECT r.id FROM runs r
WHERE r.status = 'queued' AND r.admitted_at < now() - interval '10 seconds'
   OR r.ended_at IS NOT NULL AND EXISTS (SELECT FROM run_waits w WHERE w.run_id = r.id AND w.resumed_at IS NULL)
ORDER BY r.admitted_at LIMIT 100;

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
-- The change of the run: the end of its branch on Forgejo.
UPDATE runs SET staging_commit = $2, staging_tree = $3, review = $4, requirements = $5, notes = $6, tier = $7 WHERE id = $1 AND ended_at IS NULL;

-- name: EndRun :execrows
UPDATE runs SET status = $2, end_reason = $3, end_kind = $4, too_hard = $5, ended_at = now() WHERE id = $1 AND ended_at IS NULL;

-- name: EndStepsOfRun :exec
UPDATE steps SET status = 'stopped', end_reason = 'the run has ended', ended_at = now() WHERE run_id = $1 AND status = 'running';

-- name: ReleaseWorkItem :exec
-- After a run without a change, or that made a plan, a person decides about the item. Not
-- if it has a newer run or a person has taken it, which can be when this is repeated.
UPDATE work_items w SET state = 'needs_person', updated_at = now()
FROM runs r
WHERE r.id = $1 AND w.id = r.work_item_id AND w.state = 'in_progress' AND (r.status IN ('failed', 'stopped') OR r.status = 'succeeded' AND r.settings->>'pipeline' IN ('planner', 'rework'))
  AND NOT EXISTS (SELECT FROM runs newer WHERE newer.work_item_id = w.id AND newer.created_at > r.created_at)
  AND NOT EXISTS (SELECT FROM actors a WHERE a.id = w.taken_by AND a.kind <> 'tada')
  -- A follow-up that only answers leaves its pull request as it is, and that still waits.
  AND NOT EXISTS (SELECT FROM pull_followups f WHERE f.run_id = r.id AND r.end_kind IS NOT NULL)
  -- A round that ends without a change leaves the one that it began with, and that still waits.
  AND NOT EXISTS (SELECT FROM review_rounds d JOIN runs o ON o.id = d.of_run_id WHERE d.run_id = r.id AND o.withdrawn_at IS NULL);

-- name: FindWorkingAgent :one
-- The newest step of the run whose agent has not ended. Its run has not ended
-- either, because the end of a run stops its steps.
SELECT s.id, a.position, (a.interrupt_requested_at IS NOT NULL)::boolean AS interrupt_requested, a.for_pause,
       w.repository_id, r.work_item_id
FROM steps s
JOIN agent_runs a ON a.step_id = s.id
JOIN runs r ON r.id = s.run_id
JOIN work_items w ON w.id = r.work_item_id
WHERE s.run_id = $1 AND s.status = 'running' AND a.reason IS NULL
ORDER BY s.started_at DESC, s.id DESC LIMIT 1;

-- name: CreateRunMessage :exec
INSERT INTO run_messages (step_id, person_id, text) VALUES ($1, $2, $3);

-- name: ListAgentsOfRun :many
SELECT a.step_id, a.event_count, a.reason, a.detail, (a.interrupt_requested_at IS NOT NULL)::boolean AS interrupt_requested,
       p.object_key AS patch_key,
       (SELECT count(*) FROM run_messages m WHERE m.step_id = a.step_id)::integer AS messages,
       (SELECT count(*) FROM run_messages m WHERE m.step_id = a.step_id AND m.delivered_at IS NULL)::integer AS undelivered_messages
FROM agent_runs a
JOIN steps s ON s.id = a.step_id
LEFT JOIN artifacts p ON p.id = a.patch_artifact_id
WHERE s.run_id = $1;

-- name: ListStepCosts :many
SELECT c.step_id, coalesce(sum(c.cost_microeuro), 0)::bigint AS cost_microeuro
FROM model_calls c JOIN steps s ON s.id = c.step_id
WHERE s.run_id = $1
GROUP BY c.step_id;

-- name: ListGateResultsOfRun :many
SELECT g.step_id, g.gate, g.tree_hash, g.outcome, g.summary, g.not_checked, e.object_key AS evidence_key
FROM gate_results g
JOIN steps s ON s.id = g.step_id
LEFT JOIN artifacts e ON e.id = g.evidence_artifact_id
WHERE s.run_id = $1
ORDER BY g.created_at, g.id;

-- name: IsTranscriptDeleted :one
SELECT (transcript_deleted_at IS NOT NULL)::boolean FROM runs WHERE id = $1;
