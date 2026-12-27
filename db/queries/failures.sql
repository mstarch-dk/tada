-- name: ListFailureClasses :many
SELECT name, cause, about FROM failure_classes ORDER BY name;

-- name: ListRunsWithoutClass :many
-- Failed runs that these rules have not looked at. The oldest first.
-- run_results is read for each of these runs alone. Postgres cannot guess how
-- many runs have a result, and compared all of them with all items in a join.
WITH waiting AS MATERIALIZED (
    SELECT f.id, f.ended_at FROM runs f
    LEFT JOIN failure_checks c ON c.run_id = f.id
    WHERE f.status = 'failed' AND (c.run_id IS NULL OR c.rules_sha256 <> @rules_sha256::text)
      AND NOT EXISTS (SELECT FROM run_classifications k WHERE k.run_id = f.id)
)
SELECT w.id AS run_id FROM waiting w
WHERE (SELECT r.result FROM run_results r WHERE r.run_id = w.id) = 'failed'
ORDER BY w.ended_at, w.id
LIMIT 100;

-- name: GetFailedRun :one
SELECT r.result, coalesce(run.end_reason, '')::text AS end_reason, run.title, run.body, r.repository_id, p.staging_name, p.product_name, p.data_level,
       coalesce(run.settings->>'gateway_mode', 'live')::text AS gateway_mode
FROM run_results r
JOIN runs run ON run.id = r.run_id
JOIN repositories p ON p.id = r.repository_id
WHERE r.run_id = $1;

-- name: ListFailureSteps :many
-- The steps of a run in their order, with what tada and model-gateway noted. The
-- last call is without repeated requests, as in GetLastModelCall.
SELECT s.id, s.name, s.attempt, s.status, coalesce(s.end_reason, '')::text AS end_reason,
       (a.step_id IS NOT NULL)::boolean AS agent, coalesce(a.reason, '')::text AS reason, coalesce(a.detail, '')::text AS detail,
       (a.output_file IS NOT NULL)::boolean AS writes_a_file, coalesce(m.model, '')::text AS model,
       coalesce(call.status, '')::text AS call_status, coalesce(call.stop_reason, '')::text AS call_stop, coalesce(call.error, '')::text AS call_error
FROM steps s
LEFT JOIN agent_runs a ON a.step_id = s.id
LEFT JOIN run_manifests m ON m.step_id = s.id
LEFT JOIN LATERAL (
    SELECT c.status, c.stop_reason, c.error FROM model_calls c
    WHERE c.step_id = s.id AND c.status <> 'pending' AND c.stop_reason IS DISTINCT FROM 'repeated'
    ORDER BY c.started_at DESC, c.id DESC LIMIT 1
) call ON true
WHERE s.run_id = $1
ORDER BY s.started_at, s.id;

-- name: ListFailureTexts :many
-- What the gates and the agents of a run said about it, for a model that proposes a class.
SELECT 'gate'::text AS kind, s.name AS step, s.attempt, g.gate AS title, (g.outcome || ': ' || g.summary)::text AS text, g.created_at
FROM gate_results g JOIN steps s ON s.id = g.step_id
WHERE s.run_id = @run_id AND g.outcome <> 'passed'
UNION ALL
SELECT 'note'::text, s.name, s.attempt, 'closing note'::text, (n.done || E'\n' || n.decided || E'\n' || n.not_checked)::text, n.written_at
FROM run_notes n JOIN steps s ON s.id = n.step_id
WHERE s.run_id = @run_id
ORDER BY created_at DESC
LIMIT 40;

-- name: AddClass :execrows
-- Of a rule or a model. The first one stays.
INSERT INTO run_classifications (run_id, class, source, step_id, rule, model, reason, to_check)
VALUES (@run_id, @class, @source, sqlc.narg(step_id), sqlc.narg(rule), sqlc.narg(model), @reason, @to_check)
ON CONFLICT (run_id) WHERE source <> 'person' DO NOTHING;

-- name: AddClassOfPerson :exec
INSERT INTO run_classifications (run_id, class, source, step_id, person_id, reason)
VALUES (@run_id, @class, 'person', sqlc.narg(step_id), @person_id, @reason);

-- name: NoteNoRule :exec
INSERT INTO failure_checks (run_id, rules_sha256) VALUES (@run_id, @rules_sha256)
ON CONFLICT (run_id) DO UPDATE SET rules_sha256 = excluded.rules_sha256, checked_at = now();

-- name: ListRunsToAskAbout :many
-- Failed runs that no rule knows, whose repository has a model for this role and
-- is not paused. The newest first, because they help most. Not those that were
-- replayed: their recording has no answer to this question.
SELECT r.run_id, r.repository_id FROM run_results r
JOIN failure_checks c ON c.run_id = r.run_id
JOIN runs run ON run.id = r.run_id
JOIN repositories p ON p.id = r.repository_id
WHERE r.result = 'failed' AND c.asked_at IS NULL AND c.rules_sha256 = @rules_sha256::text AND p.paused_at IS NULL
  AND run.settings->>'gateway_mode' IS DISTINCT FROM 'replay'
  AND NOT EXISTS (SELECT FROM run_classifications k WHERE k.run_id = r.run_id)
  AND EXISTS (SELECT FROM role_models m WHERE m.role = @role AND (m.repository_id = r.repository_id OR m.repository_id IS NULL))
ORDER BY r.ended_at DESC, r.run_id
LIMIT 500;

-- name: ClaimQuestion :execrows
-- Only one worker asks, and only once for each run: a question costs money.
UPDATE failure_checks SET asked_at = now() WHERE run_id = $1 AND asked_at IS NULL;

-- name: SetQuestionRun :exec
UPDATE failure_checks SET question_run_id = $2 WHERE run_id = $1;

-- name: SetQuestionProblem :exec
UPDATE failure_checks SET problem = @problem WHERE run_id = @run_id;

-- name: CreateQuestionPerson :one
-- Who the classifier is, in the tables that need a person. Nobody can log in as it.
INSERT INTO people (issuer, subject, login) VALUES ('tada failures', 'failures', 'failures')
ON CONFLICT (issuer, subject) DO UPDATE SET login = EXCLUDED.login
RETURNING id;

-- name: CreateQuestionRepository :one
-- With the data level of the repository whose failure it is about, so that
-- model-gateway refuses the same models. Its name has no slash, so it is on no
-- git host and no service looks for it.
INSERT INTO repositories (staging_name, product_name, data_level, data_level_set_by, data_level_set_at, data_level_reason)
VALUES ('failures:' || @data_level::text, 'failures:' || @data_level::text, @data_level::text, 'tada', now(), 'the same as the repositories whose failures it is about')
ON CONFLICT (staging_name) DO UPDATE SET staging_name = EXCLUDED.staging_name
RETURNING id;

-- name: CreateQuestionItem :one
INSERT INTO work_items (repository_id, type, state, title, body, created_by) VALUES ($1, 'bug', 'done', $2, $3, $4)
RETURNING id;

-- name: CreateQuestionRun :one
-- Without admitted_at, so it takes no place from other runs. It works on no commit.
INSERT INTO runs (work_item_id, status, title, body, base_commit, cost_limit_microeuro, started_by, settings)
VALUES ($1, 'running', $2, $3, repeat('0', 40), $4, $5, $6)
RETURNING id;

-- name: CreateQuestionStep :one
INSERT INTO steps (run_id, name) VALUES ($1, 'classify') RETURNING id;

-- name: EndQuestionSteps :exec
UPDATE steps SET status = @status, ended_at = now() WHERE run_id = @run_id AND status = 'running';

-- name: EndLeftQuestions :exec
-- Of a worker that died. Their tokens end with them.
WITH ended AS (
    UPDATE runs r SET status = 'failed', end_reason = 'the worker ended before the answer', ended_at = now()
    FROM work_items w, repositories p
    WHERE w.id = r.work_item_id AND p.id = w.repository_id AND p.staging_name LIKE 'failures:%'
      AND r.ended_at IS NULL AND r.created_at < now() - make_interval(secs => @seconds::integer)
    RETURNING r.id
), stopped AS (
    UPDATE steps SET status = 'stopped', end_reason = 'the run has ended', ended_at = now() WHERE status = 'running' AND run_id IN (SELECT id FROM ended)
)
UPDATE failure_checks SET problem = 'the worker ended before the answer' WHERE question_run_id IN (SELECT id FROM ended) AND problem IS NULL;

-- name: CountResults :many
-- What came of the runs since a time, by the model and the pipeline of the agent
-- that made the change, or whose step the class names. An empty class: none yet.
SELECT r.result, coalesce(k.class, '')::text AS class, coalesce(k.cause, '')::text AS cause, coalesce(k.source, '')::text AS source,
       coalesce(k.settled, false)::boolean AS settled,
       coalesce(m.model, '')::text AS model, coalesce(pipeline.name, '')::text AS pipeline, coalesce(pipeline.version, 0)::integer AS version,
       (CASE WHEN coalesce(pipeline.version, 0) = 0 THEN coalesce(m.tada_version, '') ELSE '' END)::text AS tada_version,
       count(*) AS runs
FROM run_results r
JOIN runs run ON run.id = r.run_id
JOIN repositories p ON p.id = r.repository_id
LEFT JOIN run_classes k ON k.run_id = r.run_id
LEFT JOIN LATERAL (
    SELECT s.id FROM steps s JOIN agent_runs a ON a.step_id = s.id
    WHERE s.run_id = r.run_id ORDER BY a.output_file IS NOT NULL, s.started_at DESC, s.id DESC LIMIT 1
) last ON true
LEFT JOIN run_manifests m ON m.step_id = coalesce(k.step_id, last.id)
LEFT JOIN LATERAL (
    SELECT d->>'name' AS name, (d->>'version')::integer AS version FROM jsonb_array_elements(m.definitions) d WHERE d->>'kind' = 'pipeline' LIMIT 1
) pipeline ON true
WHERE r.ended_at > @since AND (@repository::text = '' OR p.staging_name = @repository OR p.product_name = @repository)
  AND (@made_up::boolean OR coalesce(run.settings->>'gateway_mode', 'live') NOT IN ('fake', 'replay'))
GROUP BY 1, 2, 3, 4, 5, 6, 7, 8, 9
ORDER BY 1, 2, 6, 7, 8, 9, 4;

-- name: CountChecked :many
-- How often a person said the same as a rule or a model.
SELECT first.source, count(*) AS checked, count(*) FILTER (WHERE k.class = first.class) AS agreed
FROM run_classes k
JOIN run_classifications first ON first.run_id = k.run_id AND first.source <> 'person'
JOIN run_results r ON r.run_id = k.run_id
JOIN runs run ON run.id = r.run_id
JOIN repositories p ON p.id = r.repository_id
WHERE k.source = 'person' AND r.ended_at > @since AND (@repository::text = '' OR p.staging_name = @repository OR p.product_name = @repository)
  AND (@made_up::boolean OR coalesce(run.settings->>'gateway_mode', 'live') NOT IN ('fake', 'replay'))
GROUP BY first.source ORDER BY first.source;

-- name: ListFailuresToCheck :many
-- Failed runs without a class, and the sample that a person confirms. Those
-- without a class first.
SELECT r.run_id, r.ended_at, p.product_name, run.title, coalesce(run.end_reason, '')::text AS end_reason,
       coalesce(k.class, '')::text AS class, coalesce(k.cause, '')::text AS cause, coalesce(k.source, '')::text AS source,
       coalesce(k.rule, k.model, '')::text AS said_by, coalesce(k.reason, '')::text AS reason, coalesce(c.problem, '')::text AS problem,
       count(*) OVER () AS total
FROM run_results r
JOIN runs run ON run.id = r.run_id
JOIN repositories p ON p.id = r.repository_id
LEFT JOIN run_classes k ON k.run_id = r.run_id
LEFT JOIN failure_checks c ON c.run_id = r.run_id
WHERE r.result = 'failed' AND (k.run_id IS NULL OR k.to_check) AND (@repository::text = '' OR p.staging_name = @repository OR p.product_name = @repository)
  AND (@made_up::boolean OR coalesce(run.settings->>'gateway_mode', 'live') NOT IN ('fake', 'replay'))
ORDER BY k.run_id IS NOT NULL, r.ended_at DESC, r.run_id
LIMIT 50;
