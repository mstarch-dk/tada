-- name: GetControls :one
SELECT * FROM run_controls;

-- name: LockControls :one
-- Whoever lets a run begin, stops runs or pauses something holds this row, so
-- that these never overtake each other.
SELECT * FROM run_controls FOR UPDATE;

-- name: SetLimits :exec
UPDATE run_controls SET run_cost_microeuro = $1, unusual_cost_microeuro = $2, day_cost_microeuro = $3, runs_at_once = $4,
    step_limit = $5, try_seconds = $6, quiet_seconds = $7, run_seconds = $8, lost_seconds = $9, failures_in_a_row = $10, planning_cost_microeuro = $11,
    open_changes = $12, day_cost_ceiling_microeuro = $13, planning_cost_ceiling_microeuro = $14, runs_at_once_ceiling = $15, open_changes_ceiling = $16;

-- name: SetLimitsBelowCeilings :exec
-- For api, which may change nothing else here. The database refuses a value above
-- its ceiling.
UPDATE run_controls SET day_cost_microeuro = $1, planning_cost_microeuro = $2, runs_at_once = $3, open_changes = $4;

-- name: GetUse :one
-- What limits the next run. Runs in the modes fake and replay cost nothing. An
-- active run can still spend the rest of its own limit, so that counts too.
WITH active AS (
    SELECT r.cost_limit_microeuro, coalesce(r.settings->>'gateway_mode', 'live') NOT IN ('fake', 'replay') AS paid,
           (SELECT coalesce(sum(c.cost_microeuro), 0) FROM model_calls c JOIN steps s ON s.id = c.step_id WHERE s.run_id = r.id) AS spent
    FROM runs r
    WHERE r.admitted_at IS NOT NULL AND r.ended_at IS NULL
)
SELECT (SELECT count(*) FROM active) AS active,
       (SELECT coalesce(sum(greatest(cost_limit_microeuro - spent, 0)) FILTER (WHERE paid), 0) FROM active)::bigint AS reserved_microeuro,
       (SELECT coalesce(sum(cost_microeuro), 0) FROM model_calls
         WHERE started_at > now() - interval '24 hours' AND provider NOT IN ('fake', 'replay'))::bigint AS spent_microeuro;

-- name: ListWaitingRuns :many
-- The oldest first, and those of paused repositories last.
SELECT r.id, r.created_at, r.cost_limit_microeuro, (coalesce(r.settings->>'gateway_mode', 'live') NOT IN ('fake', 'replay'))::boolean AS paid,
       p.id AS repository_id, p.staging_name, p.paused_at, p.paused_reason,
       (can_become_pull(r.settings) AND NOT EXISTS (SELECT FROM pull_followups f WHERE f.run_id = r.id)
           AND NOT EXISTS (SELECT FROM review_rounds d WHERE d.run_id = r.id))::boolean AS can_become_pull, -- another one: a follow-up has its pull request already, and a round the place of its change
       (p.side_by_side_at IS NOT NULL)::boolean AS side_by_side, (SELECT count(*) FROM open_changes o WHERE o.repository_id = p.id) AS open_changes,
       EXISTS (SELECT FROM run_holds h WHERE h.run_id = r.id)::boolean AS held
FROM runs r
JOIN work_items w ON w.id = r.work_item_id
JOIN repositories p ON p.id = w.repository_id
WHERE r.status = 'queued' AND r.admitted_at IS NULL
ORDER BY p.paused_at IS NOT NULL, r.created_at, r.id
LIMIT 100;

-- name: ListHeldRepositories :many
-- Where no run that changes code begins, whatever the pauses: changes still wait
-- in staging/main, or as many are open as a person should have to read.
SELECT p.staging_name, (p.side_by_side_at IS NOT NULL)::boolean AS side_by_side, o.open_changes,
       ARRAY(SELECT c.item_number FROM open_changes c WHERE c.repository_id = p.id AND NOT c.works ORDER BY c.run_id LIMIT 20)::text[] AS waiting
FROM repositories p CROSS JOIN LATERAL (SELECT count(*) AS open_changes FROM open_changes c WHERE c.repository_id = p.id) o
WHERE p.side_by_side_at IS NULL OR o.open_changes >= @most::bigint
ORDER BY p.staging_name;

-- name: AdmitRun :execrows
-- The right to pull packages is the one of now, of the person who started the
-- run or released its item (ADR-0021).
UPDATE runs SET admitted_at = now(), deadline = now() + make_interval(secs => @run_seconds::integer),
    pull_packages = EXISTS (SELECT FROM role_bindings b WHERE b.person_id = runs.started_by AND b.role = ANY (@pullers::text[]))
WHERE id = @id AND admitted_at IS NULL AND ended_at IS NULL;

-- name: LowerLimitsOfRun :exec
-- A budget can only lower a limit. A run that has ended stays as it is.
UPDATE runs SET cost_limit_microeuro = least(cost_limit_microeuro, @cost_microeuro::bigint),
    deadline = least(deadline, admitted_at + make_interval(secs => @seconds::integer))
WHERE id = @id AND ended_at IS NULL;

-- name: LowerLimitsOfStep :exec
-- least leaves out a limit that is not set yet.
UPDATE steps SET cost_limit_microeuro = least(cost_limit_microeuro, @cost_microeuro::bigint), call_limit = least(call_limit, @calls::integer)
WHERE id = @id AND status = 'running';

-- name: ListActiveRuns :many
SELECT r.id, r.status, r.admitted_at, p.staging_name
FROM runs r
JOIN work_items w ON w.id = r.work_item_id
JOIN repositories p ON p.id = w.repository_id
WHERE r.admitted_at IS NOT NULL AND r.ended_at IS NULL
ORDER BY r.admitted_at, r.id;

-- name: ListPausedRepositories :many
SELECT staging_name, paused_at, paused_reason FROM repositories WHERE paused_at IS NOT NULL ORDER BY staging_name;

-- name: ListOwnPauses :many
-- The repositories that tada itself has paused, and not a person, whose entry has
-- a command. The first pause stays, so the last entry is about this one. kind is
-- cost or failures, and empty for a pause from before there was one.
SELECT p.staging_name, coalesce(last.data->>'kind', '')::text AS kind
FROM repositories p
LEFT JOIN LATERAL (SELECT e.data FROM events e WHERE e.repository_id = p.id AND e.type = 'repository.paused' ORDER BY e.id DESC LIMIT 1) last ON true
WHERE p.paused_at IS NOT NULL AND last.data->>'command' IS NULL
ORDER BY p.staging_name;

-- name: GetPause :one
-- Whether something of a repository may begin. For whoever acts on a run, such
-- as a promotion: internal/pipeline/README.md.
SELECT (c.paused_at IS NOT NULL OR p.paused_at IS NOT NULL)::boolean AS paused, coalesce(c.paused_reason, p.paused_reason, '')::text AS reason
FROM repositories p, run_controls c
WHERE p.id = $1;

-- name: PauseEverything :execrows
-- The first reason stays.
UPDATE run_controls SET paused_at = now(), paused_reason = @reason::text WHERE paused_at IS NULL;

-- name: ResumeEverything :execrows
UPDATE run_controls SET paused_at = NULL, paused_reason = NULL WHERE paused_at IS NOT NULL;

-- name: PauseRepository :execrows
UPDATE repositories SET paused_at = now(), paused_reason = @reason::text WHERE id = @id AND paused_at IS NULL;

-- name: ResumeRepository :execrows
UPDATE repositories SET paused_at = NULL, paused_reason = NULL, failures_count_from = now() WHERE id = @id AND paused_at IS NOT NULL;

-- name: StopRuns :many
-- Every run that has not ended, or those of one repository, or one. One
-- statement, so that no run is stopped without its entry in the audit log. The
-- work items go back to a person here and not in the workflow, which perhaps
-- does not work.
WITH stopped AS (
    UPDATE runs r SET status = 'stopped', ended_at = now(), end_reason = @reason::text
    FROM work_items w
    WHERE w.id = r.work_item_id AND r.ended_at IS NULL
      AND (sqlc.narg(run_id)::uuid IS NULL OR r.id = sqlc.narg(run_id)::uuid)
      AND (sqlc.narg(repository_id)::uuid IS NULL OR w.repository_id = sqlc.narg(repository_id)::uuid)
    RETURNING r.id, r.work_item_id, w.repository_id
), ended AS (
    UPDATE steps SET status = 'stopped', ended_at = now(), end_reason = @reason::text
    WHERE status = 'running' AND run_id IN (SELECT id FROM stopped)
), released AS (
    -- needs_info: the run waited for an answer.
    UPDATE work_items SET state = 'needs_person', updated_at = now()
    WHERE state IN ('in_progress', 'needs_info') AND id IN (SELECT s.work_item_id FROM stopped s WHERE NOT EXISTS (SELECT FROM review_rounds d WHERE d.run_id = s.id))
), waits_again AS (
    -- The change that a round began with waits again. If a person has just refused
    -- it, that decision has moved the item.
    UPDATE work_items w SET state = CASE WHEN o.withdrawn_at IS NULL THEN 'in_progress' ELSE 'needs_person' END, updated_at = now(),
        taken_by = CASE WHEN o.withdrawn_at IS NULL THEN actor_id('tada', NULL, NULL, NULL) ELSE w.taken_by END
    FROM stopped s JOIN review_rounds d ON d.run_id = s.id JOIN runs o ON o.id = d.of_run_id
    WHERE w.id = s.work_item_id AND (w.state = 'needs_info' OR w.state = 'in_progress' AND o.withdrawn_at IS NULL)
), logged AS (
    INSERT INTO events (type, service, person_id, repository_id, work_item_id, run_id, data)
    SELECT 'run.stopped', @service, sqlc.narg(person_id)::uuid, repository_id, work_item_id, id, jsonb_build_object('reason', @reason::text, 'command', @command::text)
    FROM stopped
)
SELECT id FROM stopped;

-- name: ListLostRuns :many
-- Runs over the time of the whole run, which should have ended themselves 15
-- minutes before, and runs without a sign of life.
WITH seen AS (
    SELECT r.id, r.deadline, greatest(r.admitted_at,
               (SELECT max(greatest(s.started_at, s.ended_at, a.progress_at)) FROM steps s LEFT JOIN agent_runs a ON a.step_id = s.id WHERE s.run_id = r.id)) AS sign
    FROM runs r WHERE r.admitted_at IS NOT NULL AND r.ended_at IS NULL
)
SELECT seen.id, (seen.deadline < now() - interval '15 minutes')::boolean AS late
FROM seen, run_controls c
WHERE seen.deadline < now() - interval '15 minutes' OR seen.sign < now() - make_interval(secs => c.lost_seconds);

-- name: GetRunCost :one
SELECT w.repository_id, p.staging_name, p.failures_count_from,
       (SELECT coalesce(sum(c.cost_microeuro), 0) FROM model_calls c JOIN steps s ON s.id = c.step_id WHERE s.run_id = r.id)::bigint AS cost_microeuro
FROM runs r
JOIN work_items w ON w.id = r.work_item_id
JOIN repositories p ON p.id = w.repository_id
WHERE r.id = $1;

-- name: ListLastEndings :many
-- A run that a person stopped says nothing about the repository, and neither does
-- one whose item was only too hard.
SELECT r.status FROM runs r
JOIN work_items w ON w.id = r.work_item_id
WHERE w.repository_id = @repository_id AND r.status IN ('succeeded', 'failed') AND NOT r.too_hard AND r.ended_at > @since
ORDER BY r.ended_at DESC, r.id DESC
LIMIT @count;

-- name: GetLastPatch :one
SELECT p.object_key, p.sha256 FROM artifacts p
JOIN steps s ON s.id = p.step_id
WHERE s.run_id = $1 AND p.type = 'patch'
ORDER BY s.started_at DESC LIMIT 1;
