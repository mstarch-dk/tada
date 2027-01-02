-- name: GetChange :one
-- The change of a run, for the person who decides about it and for integrations.
SELECT r.id, r.status, r.title, r.staging_commit, r.staging_tree, r.review, r.requirements, r.notes, r.tier, (r.end_kind IS NOT DISTINCT FROM 'draft')::boolean AS draft, r.end_reason, coalesce(r.work_type, '')::text AS work_type, r.withdrawn_reason, r.work_item_id, r.ended_at,
       w.number AS item_number, w.state AS work_item_state, w.source_url, w.repository_id, p.staging_name, p.product_host, p.product_name,
       r.base_commit, r.created_at, r.without_approval, coalesce(r.mode, '')::text AS mode, coalesce(r.review_policy, '')::text AS review_policy, coalesce(r.review_from, '')::text AS review_from, r.reads_elsewhere, w.public, (w.public OR EXISTS (SELECT FROM product_looks l WHERE l.repository_id = p.id AND l.looked_at IS NOT NULL AND l.private))::boolean AS note_may_show, (p.side_by_side_at IS NOT NULL)::boolean AS side_by_side,
       -- The change of a round has the work of the runs before it in it.
       EXISTS (SELECT FROM takeovers t WHERE (t.run_id = r.id OR t.run_id IN (SELECT unnest(ARRAY[d.of_run_id, d.first_run_id]) FROM review_rounds d WHERE d.run_id = r.id)) AND t.landed_at IS NOT NULL) AS by_person_too,
       EXISTS (SELECT FROM review_rounds d WHERE r.id IN (d.run_id, d.of_run_id)) AS review_asked,
       (SELECT coalesce(sum(c.cost_microeuro), 0)::bigint FROM model_calls c JOIN steps s ON s.id = c.step_id WHERE s.run_id = r.id) AS cost_microeuro
FROM runs r
JOIN work_items w ON w.id = r.work_item_id
JOIN repositories p ON p.id = w.repository_id
WHERE r.id = $1;

-- name: LockChange :one
-- Two decisions about one change wait for each other, and a decision waits for
-- integrations, which may withdraw the change.
SELECT withdrawn_at IS NULL AS waiting FROM runs WHERE id = $1 FOR UPDATE;

-- name: GetOrigin :one
-- Where the work on a change came from. Only calls to a real provider count: with
-- the modes fake and replay, no model has worked on this change. The change of a
-- round has the work of the runs before it in it.
SELECT (SELECT count(*) FROM model_calls c JOIN steps s ON s.id = c.step_id
         WHERE s.run_id = ANY (made.by) AND c.status = 'succeeded' AND c.provider NOT IN ('fake', 'replay')) AS real_calls,
       (SELECT count(*) FROM model_calls c JOIN steps s ON s.id = c.step_id
         WHERE s.run_id = ANY (made.by) AND c.provider IN ('fake', 'replay')) AS made_up_calls,
       (SELECT count(*) FROM run_manifests m JOIN steps s ON s.id = m.step_id WHERE s.run_id = ANY (made.by)) AS agents,
       (SELECT count(*) FROM run_manifests m JOIN steps s ON s.id = m.step_id
         WHERE s.run_id = ANY (made.by) AND (m.gateway_mode NOT IN ('live', 'record') OR m.executor LIKE 'fake:%')) AS made_up_agents
FROM runs r CROSS JOIN LATERAL (SELECT r.id || ARRAY(SELECT unnest(ARRAY[d.of_run_id, d.first_run_id]) FROM review_rounds d WHERE d.run_id = r.id) AS by) made WHERE r.id = $1;

-- name: ListResultsForTree :many
-- What the last gates that ran for this tree in this run said.
SELECT g.gate, g.outcome, g.summary, g.not_checked, g.for_person
FROM gate_results g
WHERE g.tree_hash = @tree_hash AND g.step_id = (
    SELECT s.id FROM steps s
    WHERE s.run_id = @run_id AND EXISTS (SELECT FROM gate_results own WHERE own.step_id = s.id AND own.tree_hash = @tree_hash)
    ORDER BY s.started_at DESC, s.attempt DESC LIMIT 1)
ORDER BY g.created_at, g.id;

-- name: GetEvidence :one
-- What a person sees before the decision: internal/promotion/evidence.go.
SELECT a.type, a.object_key, a.sha256
FROM artifacts a JOIN steps s ON s.id = a.step_id
WHERE s.run_id = @run_id AND a.type = ANY(@types::text[])
ORDER BY a.created_at DESC, a.id DESC LIMIT 1;

-- name: GetLastAnswer :one
-- The last words of the agent in a step.
SELECT coalesce(data->>'text', '')::text AS text FROM agent_events
WHERE step_id = $1 AND type = 'answer' ORDER BY number DESC LIMIT 1;

-- name: GetApproval :one
SELECT a.id, a.decision, a.reason, a.is_exception, a.decided_at, a.in_spite_of, p.login
FROM approvals a JOIN people p ON p.id = a.decided_by
WHERE a.run_id = $1 AND a.tree_hash = $2;

-- name: WithdrawChange :execrows
-- Nothing is promoted any more, and integrations closes the pull request, if there is one.
UPDATE runs r SET withdrawn_at = now(), withdrawn_reason = @reason::text
WHERE r.id = @id AND r.withdrawn_at IS NULL
  AND NOT EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status = 'merged');

-- name: GiveToPerson :exec
UPDATE work_items w SET state = 'needs_person', updated_at = now()
FROM runs r WHERE r.id = $1 AND w.id = r.work_item_id AND w.state = 'in_progress'
  AND NOT EXISTS (SELECT FROM actors a WHERE a.id = w.taken_by AND a.kind <> 'tada');

-- name: ListRepositories :many
-- Those on a git host. An evaluation has some without a slash (evals.sql).
SELECT id, staging_name, product_host, product_name FROM repositories WHERE staging_name LIKE '%/%' ORDER BY staging_name;

-- name: TryLockRepository :one
-- Held by the connection, so it ends with a service that dies.
SELECT pg_try_advisory_lock(hashtextextended('promotion ' || @repository::text, 0))::boolean;

-- name: UnlockRepository :exec
SELECT pg_advisory_unlock(hashtextextended('promotion ' || @repository::text, 0));

-- name: ListWaitingChanges :many
-- The changes without a pull request, the oldest first.
SELECT r.id FROM runs r JOIN work_items w ON w.id = r.work_item_id
WHERE w.repository_id = $1 AND r.status = 'succeeded' AND r.staging_tree IS NOT NULL AND r.withdrawn_at IS NULL
  AND NOT EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status IN ('opening', 'open', 'merged', 'replaced'))
ORDER BY r.created_at, r.id;

-- name: GoSideBySide :execrows
-- Once nothing waits in staging/main any more. A run that still works there
-- cannot deliver: its base is not on the main of the product.
UPDATE repositories p SET side_by_side_at = now()
WHERE p.id = $1 AND p.side_by_side_at IS NULL
  AND NOT EXISTS (SELECT FROM open_changes c WHERE c.repository_id = p.id AND NOT c.works);

-- name: GetPlaces :one
-- How many changes of a repository are open or can still get there.
SELECT (p.side_by_side_at IS NOT NULL)::boolean AS side_by_side, (SELECT count(*) FROM open_changes c WHERE c.repository_id = p.id) AS open_changes,
       (SELECT count(*) FROM promotions m WHERE m.repository_id = p.id AND m.status IN ('opening', 'open')) AS promotions,
       ARRAY(SELECT c.item_number FROM open_changes c WHERE c.repository_id = p.id AND NOT c.works ORDER BY c.run_id LIMIT 20)::text[] AS waiting,
       l.open_changes AS most_open
FROM repositories p, run_controls l WHERE p.id = $1;

-- name: GetPromotion :one
SELECT id, run_id, tree_hash, staging_commit, status, pull_request_number, merge_commits, merged_at, coalesce(branch, 'tada/' || run_id)::text AS branch, permission_id
FROM promotions WHERE run_id = $1 ORDER BY created_at DESC, id DESC LIMIT 1;

-- name: ListActivePromotions :many
-- In the order of their pull requests, which is that of the prepared row.
SELECT p.id, p.run_id, p.tree_hash, p.status, p.pull_request_number, coalesce(p.branch, 'tada/' || p.run_id)::text AS branch, p.permission_id, (r.withdrawn_at IS NOT NULL)::boolean AS withdrawn, r.withdrawn_reason
FROM promotions p JOIN runs r ON r.id = p.run_id
WHERE p.repository_id = $1 AND p.status IN ('opening', 'open')
ORDER BY p.pull_request_number NULLS LAST, p.created_at, p.id;

-- name: CreatePromotion :exec
-- The keys of the table refuse a tree that nobody approved, and a second
-- promotion of the run.
INSERT INTO promotions (run_id, approval_id, tree_hash, staging_commit, repository_id, branch)
SELECT r.id, a.id, a.tree_hash, @staging_commit, w.repository_id, @branch::text
FROM approvals a JOIN runs r ON r.id = a.run_id JOIN work_items w ON w.id = r.work_item_id
WHERE a.id = @approval_id AND r.withdrawn_at IS NULL;

-- name: CreatePromotionWithoutApproval :exec
-- Load has looked at everything. What can change at the same moment is asked here
-- again: the permission, when the run began, the mark of the item, and whether
-- somebody asked for a review.
INSERT INTO promotions (run_id, permission_id, tree_hash, staging_commit, repository_id, branch)
SELECT r.id, p.id, r.staging_tree, r.staging_commit, w.repository_id, @branch::text
FROM runs r JOIN work_items w ON w.id = r.work_item_id
JOIN unattended_permissions p ON p.repository_id = w.repository_id AND p.ended_at IS NULL AND r.created_at > p.allowed_at
WHERE r.id = @run_id AND p.id = @permission_id AND r.without_approval AND r.withdrawn_at IS NULL
  AND NOT EXISTS (SELECT FROM review_rounds d WHERE r.id IN (d.run_id, d.of_run_id))
  AND (w.public OR w.repository_id NOT IN (SELECT o.repository_id FROM only_public_items o));

-- name: TakePromotionBack :execrows
-- One without an approval that never became a pull request. The change then waits
-- for a person.
DELETE FROM promotions WHERE id = $1 AND status = 'opening' AND permission_id IS NOT NULL;

-- name: OpenPromotion :execrows
UPDATE promotions SET status = 'open', pull_request_number = $2 WHERE id = $1 AND status = 'opening';

-- name: SetNoteShown :exec
-- What the pull request shows of the note of a run, for the merge to pass on.
UPDATE run_notes SET shown = @shown::text[] WHERE step_id = @step_id AND run_id = @run_id;

-- name: PassNotesOn :exec
-- A person has merged the pull request. It can have the changes of several runs.
UPDATE run_notes n SET passed_on_at = now()
FROM promotions m JOIN promotions o ON o.repository_id = m.repository_id AND o.pull_request_number = m.pull_request_number JOIN runs r ON r.id = o.run_id
WHERE m.id = @promotion_id AND m.status = 'merged' AND o.status IN ('merged', 'replaced') AND r.withdrawn_at IS NULL
  AND n.run_id = o.run_id AND n.shown IS NOT NULL AND n.passed_on_at IS NULL;

-- name: ClosePromotion :execrows
UPDATE promotions SET status = 'closed' WHERE id = $1 AND status IN ('opening', 'open');

-- name: MergePromotion :execrows
UPDATE promotions SET status = 'merged', pull_request_number = $2, merge_commits = $3, merged_at = $4
WHERE id = $1 AND status IN ('opening', 'open');

-- name: FinishWorkItem :exec
UPDATE work_items w SET state = 'done', updated_at = now()
FROM runs r WHERE r.id = $1 AND w.id = r.work_item_id;
