-- name: GetRunForTools :one
-- What decides whether a step may use tools at all. The name on the product host is
-- empty if it means another repository, or several: then a tool must not get it.
SELECT (r.status = 'running' AND s.status = 'running')::boolean AS active, p.id AS repository_id, p.staging_name,
       (CASE WHEN repository_named(p.product_name) = p.id THEN p.product_name ELSE '' END)::text AS product_name
FROM steps s
JOIN runs r ON r.id = s.run_id
JOIN work_items w ON w.id = r.work_item_id
JOIN repositories p ON p.id = w.repository_id
WHERE s.id = @step_id AND r.id = @run_id;

-- name: LockRunForToolCall :exec
-- Until the end of the transaction, so that two calls at the same time cannot
-- both be the last one that a run may make.
SELECT id FROM runs WHERE id = @run_id FOR NO KEY UPDATE;

-- name: CountToolCalls :one
SELECT count(*) FROM tool_calls c JOIN steps s ON s.id = c.step_id WHERE s.run_id = @run_id;

-- name: GetTool :one
SELECT * FROM tools WHERE server = @server AND tool = @tool;

-- name: CreateToolCall :one
INSERT INTO tool_calls (step_id, server, tool, definition_id, arguments, argument_bytes, status, reason, trace_id, ended_at)
VALUES (@step_id, @server, @tool, sqlc.narg(definition_id), sqlc.narg(arguments), @argument_bytes, @status, sqlc.narg(reason), @trace_id,
        CASE WHEN @status <> 'pending' THEN now() END)
RETURNING id;

-- name: GetToolCall :one
-- Only while it has no result, and only for the step that made it.
SELECT server, tool FROM tool_calls WHERE id = @id AND step_id = @step_id AND status = 'pending' FOR UPDATE;

-- name: FinishToolCall :exec
UPDATE tool_calls
SET status = @status, reason = sqlc.narg(reason), result_bytes = @result_bytes, flags = @flags, ended_at = now()
WHERE id = @id;

-- name: ListCutAnswers :many
-- How many answers of a model reached their limit in each step, and how many
-- answers of tools the agent did not get as a whole.
SELECT s.id AS step_id,
       (SELECT count(*) FROM model_calls c WHERE c.step_id = s.id AND c.stop_reason = 'max_tokens')::integer AS of_models,
       (SELECT count(*) FROM tool_calls c WHERE c.step_id = s.id AND (c.status = 'withheld' OR 'cut' = ANY(c.flags)))::integer AS of_tools
FROM steps s WHERE s.run_id = @run_id;

-- name: ListApprovedTools :many
-- What runs can use now.
SELECT t.server, t.tool, d.sha256
FROM tools t JOIN tool_definitions d ON d.id = t.approved_id
WHERE t.server = ANY(@servers::text[]);

-- name: AddToolDefinition :exec
INSERT INTO tool_definitions (server, tool, sha256, definition) VALUES (@server, @tool, @sha256, @definition)
ON CONFLICT (server, tool, sha256) DO NOTHING;

-- name: OfferTool :one
-- Returns a row only if the server offers something else than before.
INSERT INTO tools AS t (server, tool, offered_id)
SELECT d.server, d.tool, d.id FROM tool_definitions d WHERE d.server = @server AND d.tool = @tool AND d.sha256 = @sha256
ON CONFLICT (server, tool) DO UPDATE SET offered_id = EXCLUDED.offered_id, offered_at = now()
    WHERE t.offered_id IS DISTINCT FROM EXCLUDED.offered_id
RETURNING (approved_id IS NOT NULL)::boolean AS was_approved, (approved_id IS NOT DISTINCT FROM offered_id)::boolean AS usable;

-- name: WithdrawTools :many
-- What the server no longer offers.
UPDATE tools SET offered_id = NULL, offered_at = now()
WHERE server = @server AND offered_id IS NOT NULL AND NOT tool = ANY(@offered::text[])
RETURNING tool;

-- name: ListTools :many
SELECT t.server, t.tool, t.offered_at, t.approved_at, p.login AS approved_by,
       offered.sha256 AS offered_sha256, offered.definition AS offered,
       approved.sha256 AS approved_sha256, approved.definition AS approved
FROM tools t
LEFT JOIN tool_definitions offered ON offered.id = t.offered_id
LEFT JOIN tool_definitions approved ON approved.id = t.approved_id
LEFT JOIN people p ON p.id = t.approved_by
ORDER BY t.server, t.tool;

-- name: CountChangedTools :many
-- Approved tools that no run can use, because the server offers another
-- definition now, or none. One that a person blocked is not approved any more.
SELECT server, count(*) AS tools FROM tools
WHERE approved_id IS NOT NULL AND offered_id IS DISTINCT FROM approved_id
GROUP BY server ORDER BY server;

-- name: ApproveTool :execrows
-- Only what the server offers now, and only what the person has seen.
UPDATE tools t SET approved_id = d.id, approved_by = @person_id, approved_at = now()
FROM tool_definitions d
WHERE t.server = @server AND t.tool = @tool AND d.id = t.offered_id AND d.sha256 = @sha256;

-- name: BlockTool :execrows
UPDATE tools SET approved_id = NULL, approved_by = NULL, approved_at = NULL
WHERE server = @server AND tool = @tool AND approved_id IS NOT NULL;
