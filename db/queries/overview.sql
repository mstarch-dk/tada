-- For the pages in web/: internal/overview. The ids are UUIDv7, so their order
-- is that of time. The lists leave out evaluations, whose repositories have no
-- slash (evals.sql).

-- name: ListWorkItems :many
SELECT w.id, p.staging_name, w.number, w.title, w.state, w.source_url, w.created_at,
       (SELECT count(*) FROM runs r WHERE r.work_item_id = w.id)::integer AS runs,
       last.id AS last_run_id, coalesce(last.status, '')::text AS last_run_status
FROM work_items w
JOIN repositories p ON p.id = w.repository_id
LEFT JOIN LATERAL (SELECT r.id, r.status FROM runs r WHERE r.work_item_id = w.id ORDER BY r.id DESC LIMIT 1) last ON true
WHERE p.staging_name LIKE '%/%'
  AND (sqlc.narg(before)::uuid IS NULL OR w.id < sqlc.narg(before)::uuid)
ORDER BY w.id DESC
LIMIT @count;

-- name: ListRepositoriesWithItems :many
SELECT p.staging_name, p.product_name,
       (count(w.id) FILTER (WHERE w.state NOT IN ('done', 'declined')))::integer AS open_items,
       (count(w.id) FILTER (WHERE w.state = 'done'))::integer AS done_items
FROM repositories p LEFT JOIN work_items w ON w.repository_id = p.id
WHERE p.staging_name LIKE '%/%'
GROUP BY p.id ORDER BY p.staging_name;

-- name: ListRuns :many
-- The state of a change: a merged one is merged, whatever came later. After
-- that, one that has left staging was rejected or withdrawn. undecided means
-- that nobody has decided, and not that an approval would be possible.
SELECT r.id, r.work_item_id, p.staging_name, r.title, r.status, r.end_reason, r.created_at, r.ended_at,
       (SELECT coalesce(sum(c.cost_microeuro), 0)::bigint FROM model_calls c JOIN steps s ON s.id = c.step_id WHERE s.run_id = r.id) AS cost_microeuro,
       (coalesce(r.settings->>'gateway_mode', 'live') IN ('fake', 'replay') OR coalesce(r.settings->>'executor', '') LIKE 'fake:%')::boolean AS made_up,
       state.change::text AS change
FROM runs r
JOIN work_items w ON w.id = r.work_item_id
JOIN repositories p ON p.id = w.repository_id
LEFT JOIN approvals a ON a.run_id = r.id AND a.tree_hash = r.staging_tree
LEFT JOIN LATERAL (SELECT m.status FROM promotions m WHERE m.run_id = r.id ORDER BY m.created_at DESC, m.id DESC LIMIT 1) promotion ON true
CROSS JOIN LATERAL (SELECT CASE
    WHEN r.staging_tree IS NULL OR r.status <> 'succeeded' THEN ''
    WHEN promotion.status = 'merged' THEN 'merged'
    WHEN a.decision = 'rejected' THEN 'rejected'
    WHEN r.withdrawn_at IS NOT NULL AND EXISTS (SELECT FROM review_rounds d WHERE d.of_run_id = r.id AND d.replaced_at IS NOT NULL) THEN 'replaced'
    WHEN r.withdrawn_at IS NOT NULL THEN 'withdrawn'
    WHEN promotion.status IS NOT NULL THEN promotion.status
    WHEN a.decision = 'approved' THEN 'approved'
    ELSE 'undecided' END AS change) state
WHERE p.staging_name LIKE '%/%'
  AND (sqlc.narg(before)::uuid IS NULL OR r.id < sqlc.narg(before)::uuid)
  AND (sqlc.narg(work_item_id)::uuid IS NULL OR r.work_item_id = sqlc.narg(work_item_id)::uuid)
  AND (NOT @undecided::boolean OR state.change = 'undecided')
ORDER BY r.id DESC
LIMIT @count;

-- name: ListLastRuns :many
-- The runs that ended since a time, for the night in tada status: what became of
-- the change is as in ListRuns. Those that only plan are not here. Their cost is.
SELECT r.id, p.staging_name, w.number AS item, r.title, r.status, coalesce(r.end_kind, '')::text AS end_kind, coalesce(r.end_reason, '')::text AS end_reason, r.ended_at,
       coalesce(r.withdrawn_reason, '')::text AS withdrawn_reason, (r.staging_tree IS NOT NULL AND r.status = 'succeeded')::boolean AS has_change,
       coalesce(a.decision, '')::text AS decision, coalesce(promotion.status, '')::text AS promotion, coalesce(promotion.pull_request_number, 0)::integer AS pull_request,
       (SELECT coalesce(sum(c.cost_microeuro), 0)::bigint FROM model_calls c JOIN steps s ON s.id = c.step_id WHERE s.run_id = r.id AND c.provider NOT IN ('fake', 'replay')) AS cost_microeuro,
       (coalesce(r.settings->>'gateway_mode', 'live') IN ('fake', 'replay') OR coalesce(r.settings->>'executor', '') LIKE 'fake:%')::boolean AS made_up
FROM runs r
JOIN work_items w ON w.id = r.work_item_id
JOIN repositories p ON p.id = w.repository_id
LEFT JOIN approvals a ON a.run_id = r.id AND a.tree_hash = r.staging_tree
LEFT JOIN LATERAL (SELECT m.status, m.pull_request_number FROM promotions m WHERE m.run_id = r.id ORDER BY m.created_at DESC, m.id DESC LIMIT 1) promotion ON true
WHERE p.staging_name LIKE '%/%' AND r.ended_at > @since AND coalesce(r.settings->>'pipeline', '') NOT IN ('planner', 'rework')
ORDER BY r.ended_at DESC, r.id DESC
LIMIT @count;

-- name: GetGateEvidence :one
SELECT a.object_key, a.sha256, a.size_bytes
FROM gate_results g JOIN artifacts a ON a.id = g.evidence_artifact_id
WHERE g.step_id = $1 AND g.gate = $2;

-- name: ListItemsForPerson :many
-- What a person has to work on themselves. An item whose run waits is not here,
-- and neither are drafts: CountDrafts.
SELECT p.staging_name, w.number, w.title, w.state, w.for_person, open.questions
FROM work_items w
JOIN repositories p ON p.id = w.repository_id
JOIN item_readiness r ON r.item_id = w.id
CROSS JOIN LATERAL (SELECT count(*)::integer AS questions FROM item_questions q WHERE q.item_id = w.id AND q.answer IS NULL) open
WHERE p.staging_name LIKE '%/%'
  AND w.state NOT IN ('draft', 'done', 'declined')
  AND NOT EXISTS (SELECT FROM runs x WHERE x.work_item_id = w.id AND x.status = 'waiting')
  AND (w.state IN ('needs_person', 'needs_info') OR w.for_person AND r.ready OR open.questions > 0)
ORDER BY CASE w.priority WHEN 'high' THEN 1 WHEN 'low' THEN 3 ELSE 2 END, w.created_at, w.id
LIMIT @count;

-- name: CountDrafts :many
SELECT p.staging_name, count(*)::integer AS drafts
FROM work_items w JOIN repositories p ON p.id = w.repository_id
WHERE p.staging_name LIKE '%/%' AND w.state = 'draft'
GROUP BY p.id ORDER BY p.staging_name;

-- name: ListRepositoriesWithRequests :many
-- Those that a person has to answer: also one whose answer was taken back.
SELECT p.id, p.staging_name FROM repositories p
WHERE p.staging_name LIKE '%/%' AND EXISTS (SELECT FROM requests q WHERE q.repository_id = p.id AND (q.answer IS NULL OR q.answer = 'withdrawn'))
ORDER BY p.staging_name;

-- name: ListClosedItems :many
-- What an agent closed because nothing has to be done, until the person who
-- started the run agrees, or somebody opens the item. A run that tada started by
-- itself has started_by from the release. Whoever declines an opened item again
-- gives a reason of their own.
SELECT r.id, p.staging_name, w.number, w.title, w.decline_reason::text AS reason, r.ended_at
FROM runs r
JOIN work_items w ON w.id = r.work_item_id
JOIN repositories p ON p.id = w.repository_id
WHERE p.staging_name LIKE '%/%' AND r.started_by = @person_id AND r.end_kind = 'not_needed'
  AND w.state = 'declined' AND w.decline_reason = r.end_reason
  AND NOT EXISTS (SELECT FROM events e WHERE e.run_id = r.id AND e.type = 'run.agreed' AND e.person_id = @person_id)
ORDER BY r.ended_at DESC, r.id DESC
LIMIT @count;

-- name: AgreeNothingToDo :execrows
-- Only what ListClosedItems shows to this person.
INSERT INTO events (type, service, person_id, repository_id, work_item_id, run_id, data)
SELECT 'run.agreed', 'api', r.started_by, w.repository_id, w.id, r.id, '{}'
FROM runs r JOIN work_items w ON w.id = r.work_item_id
WHERE r.id = @run_id AND r.started_by = @person_id AND r.end_kind = 'not_needed'
  AND w.state = 'declined' AND w.decline_reason = r.end_reason
  AND NOT EXISTS (SELECT FROM events e WHERE e.run_id = r.id AND e.type = 'run.agreed' AND e.person_id = @person_id);
