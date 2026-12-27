-- name: IsStepRunning :one
-- Then its sandbox must stay.
SELECT EXISTS (SELECT FROM steps WHERE id = $1 AND status = 'running');

-- name: CreateAgentRun :exec
INSERT INTO agent_runs (step_id, executor) VALUES ($1, $2) ON CONFLICT (step_id) DO NOTHING;

-- name: GetAgentRun :one
SELECT a.executor, a.position, a.sandbox_created_at, a.progress_at, a.interrupt_requested_at, a.reason, a.detail, a.ended_with,
       s.run_id, s.status AS step_status, p.object_key AS patch_key
FROM agent_runs a
JOIN steps s ON s.id = a.step_id
LEFT JOIN artifacts p ON p.id = a.patch_artifact_id
WHERE a.step_id = $1;

-- name: SetSandboxCreated :exec
UPDATE agent_runs SET sandbox_created_at = coalesce(sandbox_created_at, now()) WHERE step_id = $1;

-- name: RequestInterrupt :execrows
-- Also ends the run of an agent that was only to pause.
UPDATE agent_runs SET interrupt_requested_at = coalesce(interrupt_requested_at, now()), for_pause = false
WHERE step_id = $1 AND reason IS NULL;

-- name: AdvanceAgentRun :one
-- Finds nothing if another worker has read on from this position.
UPDATE agent_runs SET position = @next, event_count = event_count + @added::bigint, progress_at = now()
WHERE step_id = @step_id AND position = @after AND reason IS NULL
RETURNING event_count;

-- name: CreateAgentEvents :copyfrom
INSERT INTO agent_events (step_id, number, type, occurred_at, data) VALUES ($1, $2, $3, $4, $5);

-- name: LockAgentRun :one
SELECT reason FROM agent_runs WHERE step_id = $1 FOR UPDATE;

-- name: EndAgentRun :exec
UPDATE agent_runs SET reason = $2, detail = $3, patch_artifact_id = $4, output_file = $5, output_tool = $6, ended_with = $7, ended_at = now()
WHERE step_id = $1 AND reason IS NULL;

-- name: EndStep :exec
UPDATE steps SET status = $2, end_reason = $3, ended_at = now() WHERE id = $1 AND status = 'running';

-- name: CreateArtifact :one
INSERT INTO artifacts (step_id, type, object_key, sha256, size_bytes) VALUES ($1, $2, $3, $4, $5)
RETURNING id;

-- name: CreateRunManifest :exec
INSERT INTO run_manifests (step_id, tada_version, executor, executor_version, model, gateway_mode, data_level,
    image_digest, environment_sha256, prompt_sha256, agents_md_sha256, tool_versions, definitions)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
ON CONFLICT (step_id) DO NOTHING;

-- name: GetLastModelCall :one
-- Without repeated requests: they got the answer of an earlier call, which says
-- how it ended.
SELECT status, stop_reason FROM model_calls
WHERE step_id = $1 AND status <> 'pending' AND stop_reason IS DISTINCT FROM 'repeated'
ORDER BY started_at DESC, id DESC
LIMIT 1;

-- name: ListUndeliveredMessages :many
SELECT id, text FROM run_messages WHERE step_id = $1 AND delivered_at IS NULL ORDER BY created_at, id;

-- name: SetMessageDelivered :exec
UPDATE run_messages SET delivered_at = coalesce(delivered_at, now()) WHERE id = $1;
