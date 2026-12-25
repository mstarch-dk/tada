-- The check before a release (TASK-21.14): internal/backlog/refused.go and
-- estimate.go.

-- name: GetTextToCheck :one
-- What an agent gets of the item itself.
SELECT p.product_name, coalesce(w.type, '')::text AS type, w.title, w.body, w.rule_wrong,
       ARRAY(SELECT c.text FROM item_criteria c WHERE c.item_id = w.id AND c.list = 'acceptance' ORDER BY c.number)::text[] AS criteria
FROM work_items w JOIN repositories p ON p.id = w.repository_id
WHERE w.id = $1;

-- name: SetRuleWrong :exec
UPDATE work_items SET rule_wrong = $2 WHERE id = $1;

-- name: ListCostsOfWork :many
-- The last paid runs of each type of work with this pipeline and this model: first those of the
-- repository, then those of all. A run that a person stopped, or that never asked a
-- model, says nothing about the cost.
WITH ended AS (
    SELECT r.id, r.work_type, w.repository_id, r.ended_at,
           (SELECT coalesce(sum(c.cost_microeuro), 0) FROM model_calls c JOIN steps s ON s.id = c.step_id WHERE s.run_id = r.id)::bigint AS cost
    FROM runs r JOIN work_items w ON w.id = r.work_item_id
    WHERE r.work_type IS NOT NULL AND r.status IN ('succeeded', 'failed') AND r.settings->>'model' = @model::text
      AND coalesce(nullif(r.settings->>'pipeline', ''), 'bugfix') = @pipeline::text
      AND coalesce(r.settings->>'gateway_mode', 'live') NOT IN ('fake', 'replay') AND coalesce(r.settings->>'executor', '') NOT LIKE 'fake:%'
), counted AS (
    SELECT e.work_type, scope.own, e.cost, row_number() OVER (PARTITION BY e.work_type, scope.own ORDER BY e.ended_at DESC, e.id DESC) AS place
    FROM ended e CROSS JOIN (SELECT true AS own UNION ALL SELECT false) scope
    WHERE e.cost > 0 AND (NOT scope.own OR e.repository_id = @repository_id::uuid)
)
SELECT work_type::text AS work_type, own::boolean AS own, count(*) AS runs,
       percentile_cont(0.5) WITHIN GROUP (ORDER BY cost)::bigint AS median, max(cost)::bigint AS highest
FROM counted WHERE place <= @most::integer
GROUP BY work_type, own ORDER BY work_type, own DESC;
