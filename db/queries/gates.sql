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
INSERT INTO gate_results (step_id, gate, tree_hash, outcome, summary, not_checked, evidence_artifact_id)
VALUES ($1, $2, $3, $4, $5, $6, $7);
