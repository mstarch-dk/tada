-- For internal/scoreboard, which decides what the facts mean.

-- name: ListWorkOfModels :many
-- Each run in which a real model worked, once for each role in it, for the items
-- with a run that ended since a time or has not ended. All runs of such an item
-- come, or its earlier failures and their cost would be missing. An implementer
-- and a planner have the cost and the time of the whole run, a reviewer its own.
-- Evaluations and questions of tada are in repositories without a slash.
WITH counted AS (
    SELECT r.*, coalesce(r.settings->>'pipeline', '') IN ('planner', 'rework') AS plans
    FROM runs r JOIN work_items w ON w.id = r.work_item_id JOIN repositories p ON p.id = w.repository_id
    WHERE p.staging_name LIKE '%/%' AND (@repository::text = '' OR p.staging_name = @repository OR p.product_name = @repository)
      AND EXISTS (SELECT FROM runs l WHERE l.work_item_id = r.work_item_id AND (l.ended_at IS NULL OR l.ended_at > @since))
      AND coalesce(r.settings->>'gateway_mode', 'live') NOT IN ('fake', 'replay') AND coalesce(r.settings->>'executor', '') NOT LIKE 'fake:%'
      AND NOT EXISTS (SELECT FROM steps s JOIN run_manifests m ON m.step_id = s.id
                      WHERE s.run_id = r.id AND (m.gateway_mode IN ('fake', 'replay') OR m.executor LIKE 'fake:%'))
), worked AS (
    SELECT s.id, s.run_id, m.model,
           CASE WHEN c.plans THEN 'planner' WHEN a.output_file IS NOT NULL THEN 'reviewer' WHEN m.step_id IS NOT NULL OR a.step_id IS NOT NULL THEN 'implementer' ELSE '' END AS role,
           extract(epoch FROM coalesce(s.ended_at, now()) - s.started_at) AS seconds,
           (SELECT coalesce(sum(k.cost_microeuro), 0) FROM model_calls k WHERE k.step_id = s.id) AS cost
    FROM counted c JOIN steps s ON s.run_id = c.id
    LEFT JOIN agent_runs a ON a.step_id = s.id
    LEFT JOIN run_manifests m ON m.step_id = s.id
), whole AS (
    SELECT run_id, sum(cost) AS cost, sum(seconds) AS seconds FROM worked GROUP BY run_id
), roles AS (
    SELECT run_id, role, model, sum(cost) AS cost, sum(seconds) AS seconds FROM worked WHERE model IS NOT NULL GROUP BY run_id, role, model
)
SELECT c.id AS run_id, c.work_item_id, o.role::text AS role, o.model::text AS model,
       (CASE WHEN c.plans THEN 'plan' ELSE coalesce(c.work_type, '') END)::text AS work_type,
       (CASE WHEN o.role = 'reviewer' THEN o.cost ELSE whole.cost END)::bigint AS cost_microeuro,
       (CASE WHEN o.role = 'reviewer' THEN o.seconds ELSE whole.seconds END)::bigint AS seconds,
       coalesce(res.result, '')::text AS result, -- empty: the run has not ended
       coalesce(k.cause, '')::text AS cause, coalesce(k.settled, false)::boolean AS settled, coalesce(blamed.role, '')::text AS blamed_role,
       coalesce(p.status, '')::text AS promotion, coalesce(m.code_edited, false)::boolean AS code_edited, (m.code_edited IS NOT NULL)::boolean AS edit_known,
       (m.reverted_at IS NOT NULL OR m.blamed_at IS NOT NULL)::boolean AS reverted,
       coalesce(c.withdrawn_reason, '')::text AS withdrawn_reason,
       (c.plans AND EXISTS (SELECT FROM plans l WHERE l.specification_id = c.work_item_id AND l.approved_at IS NOT NULL))::boolean AS plan_approved,
       (c.plans AND (SELECT coalesce(bool_and(e.state = 'declined'), false) FROM plans l JOIN work_items e ON e.id = l.epic_id WHERE l.specification_id = c.work_item_id))::boolean AS plan_declined
FROM counted c
JOIN roles o ON o.run_id = c.id
JOIN whole ON whole.run_id = c.id
LEFT JOIN run_results res ON res.run_id = c.id
LEFT JOIN run_classes k ON k.run_id = c.id
LEFT JOIN worked blamed ON blamed.id = k.step_id
LEFT JOIN LATERAL (SELECT q.id, q.status FROM promotions q WHERE q.run_id = c.id ORDER BY q.created_at DESC, q.id DESC LIMIT 1) p ON true
LEFT JOIN outcome_metrics m ON m.promotion_id = p.id AND p.status = 'merged'
ORDER BY c.work_item_id, c.created_at DESC, c.id DESC;
