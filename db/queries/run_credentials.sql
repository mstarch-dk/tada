-- name: GetRunForCredentials :one
-- What decides whether a step may get credentials, and for what.
SELECT (r.status = 'running' AND s.status = 'running')::boolean AS active, r.base_commit, p.staging_name,
       coalesce(f.head_commit, d.head_commit, r.base_commit, '')::text AS branch_commit -- a follow-up begins at the end of its pull request, and a round of a review with its change
FROM steps s
JOIN runs r ON r.id = s.run_id
JOIN work_items w ON w.id = r.work_item_id
JOIN repositories p ON p.id = w.repository_id
LEFT JOIN pull_followups f ON f.run_id = r.id LEFT JOIN review_rounds d ON d.run_id = r.id
WHERE s.id = @step_id AND r.id = @run_id;

-- name: ListRunsForCredentials :many
-- A run that waits for a person has no sandbox, so it is not active here.
SELECT r.id, (r.status = 'running')::boolean AS active, p.staging_name
FROM runs r
JOIN work_items w ON w.id = r.work_item_id
JOIN repositories p ON p.id = w.repository_id
WHERE r.id = ANY(@run_ids::uuid[]);

-- name: ListDeletedRuns :many
-- Those of the ids whose run is deleted, by the audit log.
SELECT deleted_runs(@run_ids::uuid[])::uuid AS id;

-- name: LockStagingBranches :exec
-- Until the end of the transaction: while the rule for all branches of a
-- repository is away, nobody gets access to it, and the other way round.
SELECT pg_advisory_xact_lock(hashtextextended('staging branches ' || @repository::text, 0));

-- name: RecordBranchDeleted :exec
INSERT INTO events (type, service, repository_id, run_id, data)
SELECT 'branch.deleted', 'orchestrator-worker', p.id, @run_id, jsonb_build_object('branch', @branch::text, 'commit', @commit::text)
FROM repositories p WHERE p.staging_name = @repository;
