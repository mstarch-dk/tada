-- name: GetStep :one
SELECT status, end_reason FROM steps WHERE id = $1;

-- name: LockStep :one
-- Holds the row, so that only one worker stores a result.
SELECT status FROM steps WHERE id = $1 FOR UPDATE;

-- name: GetArtifactOfStep :one
SELECT object_key, sha256 FROM artifacts WHERE step_id = $1 AND type = $2;

-- name: GetArtifactByKey :one
SELECT sha256 FROM artifacts WHERE object_key = $1 AND type = $2;

-- name: CreateArtifactIfNew :execrows
-- Two runs can record the same baseline at the same time.
INSERT INTO artifacts (step_id, type, object_key, sha256, size_bytes) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (object_key) DO NOTHING;

-- name: CreateGateResult :exec
INSERT INTO gate_results (step_id, gate, tree_hash, outcome, summary, not_checked, evidence_artifact_id, for_person)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: GetGateReportForTree :one
-- The report of the last gates that ran for this tree in this run.
SELECT a.object_key, a.sha256
FROM gate_results g JOIN steps s ON s.id = g.step_id JOIN artifacts a ON a.id = g.evidence_artifact_id
WHERE s.run_id = @run_id AND g.tree_hash = @tree_hash
ORDER BY s.started_at DESC, s.attempt DESC LIMIT 1;
