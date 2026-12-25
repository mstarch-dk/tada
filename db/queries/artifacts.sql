-- name: LockStepForInputs :one
-- Holds the row, so that the inputs of a step are fixed once.
SELECT s.run_id, s.untrusted, (r.status = 'running' AND s.status = 'running')::boolean AS active
FROM steps s JOIN runs r ON r.id = s.run_id
WHERE s.id = $1
FOR UPDATE OF s;

-- name: ListNewestArtifacts :many
-- The newest of each kind in a run.
SELECT DISTINCT ON (a.type) a.id, a.type, a.schema_version, a.sha256, a.size_bytes, a.untrusted
FROM artifacts a JOIN steps s ON s.id = a.step_id
WHERE s.run_id = @run_id AND a.type = ANY (@types::text[])
ORDER BY a.type, a.created_at DESC, a.id DESC;

-- name: CreateStepInput :exec
INSERT INTO step_inputs (step_id, type, artifact_id) VALUES ($1, $2, $3);

-- name: ListInputTypes :many
SELECT type FROM step_inputs WHERE step_id = $1 ORDER BY type;

-- name: SetStepUntrusted :exec
UPDATE steps SET untrusted = $2 WHERE id = $1;

-- name: ListStepInputs :many
-- Run and step can come from a token. The run of the artifact is compared too,
-- although step_inputs should never name one of another run.
SELECT a.id, a.type, a.schema_version, a.object_key, a.sha256, a.size_bytes, a.untrusted
FROM step_inputs i
JOIN steps s ON s.id = i.step_id
JOIN runs r ON r.id = s.run_id
JOIN artifacts a ON a.id = i.artifact_id
JOIN steps made ON made.id = a.step_id
WHERE i.step_id = @step_id AND s.run_id = @run_id AND made.run_id = s.run_id
  AND s.status = 'running' AND r.status = 'running'
ORDER BY a.type;

-- name: CreateTypedArtifact :execrows
-- The mark comes from the step, and not from who writes. Adds nothing if the
-- step has one of this kind already, does not run, or has no fixed inputs.
INSERT INTO artifacts (step_id, type, schema_version, object_key, sha256, size_bytes, untrusted)
SELECT s.id, @type, @schema_version, @object_key, @sha256, @size_bytes, s.untrusted
FROM steps s JOIN runs r ON r.id = s.run_id
WHERE s.id = @step_id AND s.untrusted IS NOT NULL AND s.status = 'running' AND r.status = 'running'
ON CONFLICT DO NOTHING;

-- name: GetTypedArtifact :one
SELECT id, type, schema_version, object_key, sha256, size_bytes, untrusted FROM artifacts WHERE step_id = $1 AND type = $2;

-- name: GetStepForArtifacts :one
SELECT s.run_id, s.untrusted, (r.status = 'running' AND s.status = 'running')::boolean AS active
FROM steps s JOIN runs r ON r.id = s.run_id
WHERE s.id = $1;
