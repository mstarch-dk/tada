-- name: CreateEvalSuite :one
-- Finds the row of the same version again.
INSERT INTO eval_suites (name, sha256) VALUES ($1, $2)
ON CONFLICT (name, sha256) DO UPDATE SET name = EXCLUDED.name
RETURNING id;

-- name: CreateEvalCase :exec
INSERT INTO eval_cases (suite_id, name, title, body, base_commit, environment, snapshot_sha256, patch, guard_checks, verdict)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (suite_id, name) DO NOTHING;

-- name: CreateEvalRun :one
INSERT INTO eval_runs (suite_id, reviewer, reviewer_sha256, mode, replay_of, repeats, tada_version)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id;

-- name: EndEvalRun :exec
UPDATE eval_runs SET status = $2, report = $3, ended_at = now() WHERE id = $1 AND status = 'running';

-- name: CreateEvalRepeat :exec
INSERT INTO eval_repeats (eval_run_id, suite_id, case_id, repeat, run_id, answer, reason, seconds)
SELECT e.id, e.suite_id, c.id, @repeat, @run_id, @answer, @reason, @seconds
FROM eval_runs e JOIN eval_cases c ON c.suite_id = e.suite_id AND c.name = @case_name
WHERE e.id = @eval_run_id;

-- name: GetEvalRepeatRun :one
-- The run of an earlier evaluation, whose recording answers again. By the name
-- of the case, because a new snapshot makes another suite.
SELECT r.run_id FROM eval_repeats r JOIN eval_cases c ON c.id = r.case_id
WHERE r.eval_run_id = @eval_run_id AND c.name = @case_name AND r.repeat = @repeat;

-- name: GetEvalCost :one
SELECT coalesce(sum(m.cost_microeuro), 0)::bigint AS cost_microeuro
FROM eval_repeats e
JOIN steps s ON s.run_id = e.run_id
JOIN model_calls m ON m.step_id = s.id
WHERE e.eval_run_id = $1;

-- name: CreateEvalPerson :one
-- Who an evaluation is, in the tables that need a person. Nobody can log in as it.
INSERT INTO people (issuer, subject, login) VALUES ('tada eval', 'eval', 'eval')
ON CONFLICT (issuer, subject) DO UPDATE SET login = EXCLUDED.login
RETURNING id;

-- name: CreateEvalRepository :one
-- Its name has no slash, so it is on no git host and no service looks for it.
INSERT INTO repositories (staging_name, product_name) VALUES (@name, @name)
ON CONFLICT (staging_name) DO UPDATE SET staging_name = EXCLUDED.staging_name
RETURNING id;

-- name: CreateEvalWorkItem :one
INSERT INTO work_items (repository_id, type, state, title, body, created_by) VALUES ($1, 'bug_fix', 'done', $2, $3, $4)
RETURNING id;

-- name: CreateEvalTadaRun :one
-- Without admitted_at, so it takes no place from the runs of the bug-fix flow.
INSERT INTO runs (work_item_id, status, title, body, base_commit, cost_limit_microeuro, started_by, settings)
VALUES ($1, 'running', $2, $3, @base_commit::text, $4, $5, $6)
RETURNING id;

-- name: CreateEvalStep :one
INSERT INTO steps (run_id, name) VALUES ($1, $2) RETURNING id;

-- name: EndEvalSteps :exec
UPDATE steps SET status = 'succeeded', ended_at = now() WHERE run_id = $1 AND status = 'running';
