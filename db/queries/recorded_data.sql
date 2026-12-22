-- name: ListExpiredTranscripts :many
SELECT r.id FROM runs r JOIN run_ends e ON e.run_id = r.id
WHERE r.transcript_deleted_at IS NULL AND e.transcript_until < now()
ORDER BY r.ended_at LIMIT 100;

-- name: ListExpiredRuns :many
-- Not while the repository has a run that works: it can use the results of the
-- tests of main, which the expired run recorded.
SELECT e.run_id FROM run_ends e
WHERE e.run_until < now() AND NOT EXISTS (
    SELECT FROM runs r JOIN work_items w ON w.id = r.work_item_id
    WHERE w.repository_id = e.repository_id AND r.admitted_at IS NOT NULL AND r.ended_at IS NULL)
ORDER BY e.run_until LIMIT 100;

-- name: ListStepIDs :many
SELECT id FROM steps WHERE run_id = $1;

-- name: ListArtifactKeys :many
SELECT a.object_key FROM artifacts a JOIN steps s ON s.id = a.step_id WHERE s.run_id = $1;

-- name: DeleteTranscript :execrows
-- One statement, so that it is never gone without its entry in the audit log.
WITH marked AS (
    UPDATE runs r SET transcript_deleted_at = now()
    FROM work_items w, run_ends e
    WHERE r.id = @run_id AND w.id = r.work_item_id AND e.run_id = r.id
      AND r.transcript_deleted_at IS NULL AND e.transcript_until < now()
    RETURNING r.id, r.work_item_id, w.repository_id, r.ended_at
), events_of_agent AS (
    DELETE FROM agent_events WHERE step_id IN (SELECT s.id FROM steps s JOIN marked ON marked.id = s.run_id)
), recordings AS (
    DELETE FROM recorded_activities WHERE step_id IN (SELECT s.id FROM steps s JOIN marked ON marked.id = s.run_id)
), messages AS (
    -- What people told the agents. The entries run.steered stay in the audit log.
    DELETE FROM run_messages WHERE step_id IN (SELECT s.id FROM steps s JOIN marked ON marked.id = s.run_id)
), tool_arguments AS (
    -- What the agents wrote. That they called stays as long as the run.
    UPDATE tool_calls SET arguments = NULL WHERE step_id IN (SELECT s.id FROM steps s JOIN marked ON marked.id = s.run_id)
)
INSERT INTO events (type, service, repository_id, work_item_id, run_id, data)
SELECT 'transcript.deleted', 'orchestrator-worker', repository_id, work_item_id, id, jsonb_build_object('ended_at', ended_at) FROM marked;

-- name: DeleteExpiredRun :one
SELECT delete_expired_run(@run_id::uuid)::boolean;

-- name: DeleteUntouchedWorkItems :execrows
-- Those without a run that nobody has changed for as long as runs are kept.
WITH gone AS (
    DELETE FROM work_items w
    USING (SELECT p.id, (SELECT d.run_days FROM data_rules d WHERE d.repository_id = p.id OR d.repository_id IS NULL
                         ORDER BY d.repository_id NULLS LAST LIMIT 1) AS days FROM repositories p) rule
    WHERE rule.id = w.repository_id AND w.updated_at < now() - make_interval(days => rule.days)
      AND NOT EXISTS (SELECT FROM runs r WHERE r.work_item_id = w.id)
    RETURNING w.id, w.repository_id, w.updated_at
)
INSERT INTO events (type, service, repository_id, work_item_id, data)
SELECT 'work_item.deleted', 'orchestrator-worker', repository_id, id, jsonb_build_object('updated_at', updated_at) FROM gone;

-- name: GetTranscriptRule :one
SELECT e.repository_id, r.work_item_id, e.transcript_role, r.transcript_deleted_at
FROM runs r JOIN run_ends e ON e.run_id = r.id WHERE r.id = $1;

-- name: ListTranscript :many
SELECT s.name, s.attempt, a.number, a.type, a.occurred_at, a.data
FROM agent_events a JOIN steps s ON s.id = a.step_id
WHERE s.run_id = $1
ORDER BY s.started_at, s.id, a.number
LIMIT @most;
