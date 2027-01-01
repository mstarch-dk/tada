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
    SELECT s.id, s.run_id, s.started_at, m.model, call.provider, call.model_version,
           CASE WHEN c.plans THEN 'planner' WHEN a.output_file IS NOT NULL THEN 'reviewer' WHEN m.step_id IS NOT NULL OR a.step_id IS NOT NULL THEN 'implementer' ELSE '' END AS role,
           extract(epoch FROM coalesce(s.ended_at, now()) - s.started_at) AS seconds,
           (SELECT coalesce(sum(k.cost_microeuro), 0) FROM model_calls k WHERE k.step_id = s.id) AS cost
    FROM counted c JOIN steps s ON s.run_id = c.id
    LEFT JOIN agent_runs a ON a.step_id = s.id
    LEFT JOIN run_manifests m ON m.step_id = s.id
    -- A call just after a start of model-gateway can lack the version.
    LEFT JOIN LATERAL (SELECT k.provider, k.model_version FROM model_calls k WHERE k.step_id = s.id AND k.model = m.model AND k.provider <> ''
                       ORDER BY k.model_version <> '' DESC, k.started_at DESC, k.id DESC LIMIT 1) call ON true
), whole AS (
    SELECT run_id, sum(cost) AS cost, sum(seconds) AS seconds FROM worked GROUP BY run_id
), roles AS (
    -- If the version changed during the run, the last one made the result.
    SELECT run_id, role, model, sum(cost) AS cost, sum(seconds) AS seconds,
           (array_agg(provider ORDER BY started_at DESC, id DESC) FILTER (WHERE provider <> ''))[1] AS provider,
           (array_agg(model_version ORDER BY started_at DESC, id DESC) FILTER (WHERE model_version <> ''))[1] AS version
    FROM worked WHERE model IS NOT NULL GROUP BY run_id, role, model
)
SELECT c.id AS run_id, c.work_item_id, o.role::text AS role, o.model::text AS model,
       coalesce(o.provider, '')::text AS provider, coalesce(o.version, '')::text AS version,
       (CASE WHEN c.plans THEN 'plan' ELSE coalesce(c.work_type, '') END)::text AS work_type,
       (CASE WHEN o.role = 'reviewer' THEN o.cost ELSE whole.cost END)::bigint AS cost_microeuro,
       (CASE WHEN o.role = 'reviewer' THEN o.seconds ELSE whole.seconds END)::bigint AS seconds,
       coalesce(res.result, '')::text AS result, -- empty: the run has not ended
       coalesce(k.cause, '')::text AS cause, coalesce(k.settled, false)::boolean AS settled, coalesce(blamed.role, '')::text AS blamed_role,
       coalesce(p.status, '')::text AS promotion, -- A person can also change the code before the pull request, after a takeover.
       (coalesce(m.code_edited, false) OR taken.landed)::boolean AS code_edited, (m.code_edited IS NOT NULL OR taken.landed)::boolean AS edit_known,
       (m.reverted_at IS NOT NULL OR m.blamed_at IS NOT NULL)::boolean AS reverted,
       coalesce(final.withdrawn_reason, '')::text AS withdrawn_reason, EXISTS (SELECT FROM pull_followups f WHERE f.run_id = c.id)::boolean AS follows_up,
       (c.plans AND EXISTS (SELECT FROM plans l WHERE l.specification_id = c.work_item_id AND l.approved_at IS NOT NULL))::boolean AS plan_approved,
       (c.plans AND (SELECT coalesce(bool_and(e.state = 'declined'), false) FROM plans l JOIN work_items e ON e.id = l.epic_id WHERE l.specification_id = c.work_item_id))::boolean AS plan_declined
FROM counted c
JOIN roles o ON o.run_id = c.id
JOIN whole ON whole.run_id = c.id
LEFT JOIN run_results res ON res.run_id = c.id
LEFT JOIN run_classes k ON k.run_id = c.id
LEFT JOIN worked blamed ON blamed.id = k.step_id
-- A change that a round of a review went on with became what the last round made of it.
JOIN LATERAL (SELECT f.id, f.withdrawn_reason FROM runs f WHERE f.id = coalesce((
    SELECT d.run_id FROM review_rounds d WHERE d.replaced_at IS NOT NULL AND EXISTS (SELECT FROM review_rounds own WHERE own.of_run_id = c.id AND own.replaced_at IS NOT NULL AND own.first_run_id = d.first_run_id)
    ORDER BY d.number DESC LIMIT 1), c.id)) final ON true
LEFT JOIN LATERAL (SELECT q.id, q.status FROM promotions q WHERE q.run_id = final.id ORDER BY q.created_at DESC, q.id DESC LIMIT 1) p ON true
CROSS JOIN LATERAL (SELECT EXISTS (SELECT FROM takeovers t WHERE t.run_id IN (c.id, final.id) AND t.landed_at IS NOT NULL) AS landed) taken
LEFT JOIN outcome_metrics m ON m.promotion_id = p.id AND p.status = 'merged'
ORDER BY c.work_item_id, c.created_at DESC, c.id DESC;

-- name: ListUseOfProviders :many
-- The calls that reached a provider: a line for each provider, and below it one
-- for each model and version. Here evaluations, planning and questions of tada count too,
-- because they say as much about a provider. An outage is what the rule
-- provider-outage of internal/failures takes for one.
SELECT c.provider, coalesce(c.model, '')::text AS model, coalesce(c.model_version, '')::text AS version, (grouping(c.model) = 1)::boolean AS total,
       count(*) AS calls,
       count(*) FILTER (WHERE c.status = 'failed' AND c.error ~ '^(no answer|status (408|429|5[0-9][0-9]):)') AS outages,
       count(*) FILTER (WHERE c.status = 'failed' AND c.error !~ '^(no answer|status (408|429|5[0-9][0-9]):)') AS other_failures,
       sum(c.retries)::bigint AS retries,
       coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY extract(epoch FROM c.ended_at - c.started_at)) FILTER (WHERE c.status = 'succeeded'), 0)::float8 AS median_seconds,
       sum(c.input_tokens + c.cache_read_tokens + c.cache_write_tokens)::bigint AS input_tokens, sum(c.cache_read_tokens)::bigint AS cached_tokens,
       sum(c.output_tokens)::bigint AS output_tokens, sum(c.cost_microeuro)::bigint AS cost_microeuro
FROM model_calls c
LEFT JOIN steps s ON s.id = c.step_id LEFT JOIN runs r ON r.id = s.run_id LEFT JOIN work_items w ON w.id = r.work_item_id
LEFT JOIN planning_work b ON b.id = c.planning_id
JOIN repositories p ON p.id = coalesce(w.repository_id, b.repository_id)
WHERE c.status IN ('succeeded', 'failed') AND c.provider NOT IN ('', 'fake', 'replay') AND c.started_at > @since
  AND (@repository::text = '' OR p.staging_name = @repository OR p.product_name = @repository)
GROUP BY GROUPING SETS ((c.provider), (c.provider, c.model, c.model_version))
ORDER BY c.provider, grouping(c.model) DESC, c.model, c.model_version;
