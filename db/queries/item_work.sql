-- What was done for an item, for its page: internal/backlog/work.go.

-- name: ListRunsOfItem :many
-- The newest first. What became of the change is as in ListRuns (overview.sql).
SELECT r.id, r.status, r.end_reason, r.created_at, r.ended_at, coalesce(p.login, '')::text AS started_by,
       (SELECT coalesce(sum(c.cost_microeuro), 0)::bigint FROM model_calls c JOIN steps s ON s.id = c.step_id WHERE s.run_id = r.id) AS cost_microeuro,
       (coalesce(r.settings->>'gateway_mode', 'live') IN ('fake', 'replay') OR coalesce(r.settings->>'executor', '') LIKE 'fake:%')::boolean AS made_up,
       (CASE
           WHEN r.staging_tree IS NULL OR r.status <> 'succeeded' THEN ''
           WHEN promotion.status = 'merged' THEN 'merged'
           WHEN a.decision = 'rejected' THEN 'rejected'
           WHEN r.withdrawn_at IS NOT NULL THEN 'withdrawn'
           WHEN promotion.status IS NOT NULL THEN promotion.status
           WHEN a.decision = 'approved' THEN 'approved'
           ELSE 'undecided' END)::text AS change
FROM runs r
LEFT JOIN people p ON p.id = r.started_by
LEFT JOIN approvals a ON a.run_id = r.id AND a.tree_hash = r.staging_tree
LEFT JOIN LATERAL (SELECT m.status FROM promotions m WHERE m.run_id = r.id ORDER BY m.created_at DESC, m.id DESC LIMIT 1) promotion ON true
WHERE r.work_item_id = $1
ORDER BY r.id DESC;

-- name: ListPullsOfItem :many
-- Those of tada, and those of people that name the item (item_pulls). A line of
-- somebody without write access did nothing, so it is not here.
SELECT m.pull_request_number::integer AS number, m.status, ''::text AS author, m.run_id, false AS completes, m.merged_at, m.created_at AS at
FROM promotions m JOIN runs r ON r.id = m.run_id
WHERE r.work_item_id = @id AND m.pull_request_number IS NOT NULL AND m.status <> 'replaced' -- a later run has it
UNION ALL
SELECT i.pull_request_number, 'merged', coalesce(i.author, ''), NULL, i.completes, i.merged_at, i.merged_at
FROM item_pulls i JOIN work_items w ON w.repository_id = i.repository_id AND w.number = i.item_number
WHERE w.id = @id AND i.result NOT IN ('no_item', 'no_write_access')
ORDER BY 7 DESC, 1 DESC;
