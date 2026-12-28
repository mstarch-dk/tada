-- name: WriteEventID :one
-- WriteEvent, for an event that a row refers to.
INSERT INTO events (type, service, person_id, repository_id, work_item_id, run_id, data)
VALUES (@type, @service, sqlc.narg(person_id), sqlc.narg(repository_id), sqlc.narg(work_item_id), sqlc.narg(run_id), @data)
RETURNING id;

-- name: StartOutcome :exec
-- From the merge on, the change counts in the revert rate.
INSERT INTO outcome_metrics (promotion_id) VALUES ($1) ON CONFLICT DO NOTHING;

-- name: GetOutcomeWatch :one
SELECT main_commit, pulls_until, watched_at FROM outcome_watch WHERE repository_id = $1;

-- name: SetOutcomeWatch :exec
INSERT INTO outcome_watch (repository_id, main_commit, pulls_until, watched_at) VALUES (@repository_id, @main_commit, @pulls_until, now())
ON CONFLICT (repository_id) DO UPDATE SET main_commit = excluded.main_commit, pulls_until = excluded.pulls_until, watched_at = now();

-- name: FirstPromotion :one
-- The watch begins with the first promotion: nothing before it can be about tada.
SELECT min(created_at)::timestamptz FROM promotions WHERE repository_id = $1;

-- name: AddOutcomeSignal :one
-- Nothing when the signal is known already.
INSERT INTO outcome_signals (repository_id, kind, commit_sha, pull_request_number, commits, target_commits, target_pulls,
                             author, author_can_write, occurred_at, event_id)
VALUES (@repository_id, @kind, sqlc.narg(commit_sha), sqlc.narg(pull_request_number), @commits::text[], @target_commits::text[],
        @target_pulls::integer[], sqlc.narg(author), sqlc.narg(author_can_write), @occurred_at, @event_id)
ON CONFLICT DO NOTHING
RETURNING id;

-- name: HasOutcomeSignal :one
SELECT EXISTS (SELECT FROM outcome_signals WHERE repository_id = @repository_id AND kind = @kind
    AND coalesce(commit_sha, '') = @commit_sha::text AND coalesce(pull_request_number, 0) = @pull_request_number::integer)::boolean;

-- name: ListOutcomeSignals :many
SELECT id, kind, coalesce(commit_sha, '')::text AS commit_sha, coalesce(pull_request_number, 0)::integer AS pull_request_number,
       commits, target_commits, target_pulls, coalesce(author, '')::text AS author, coalesce(author_can_write, false)::boolean AS author_can_write,
       occurred_at, event_id, link, link_reason, promotion_id
FROM outcome_signals WHERE repository_id = $1 ORDER BY occurred_at, id;

-- name: SetOutcomeLink :exec
UPDATE outcome_signals SET link = @link, link_reason = @link_reason, promotion_id = sqlc.narg(promotion_id)
WHERE id = @id;

-- name: ListMergedPromotions :many
SELECT p.id, p.run_id, p.pull_request_number, p.merge_commits, p.merged_at::timestamptz AS merged_at,
       m.reverted_at, m.revert_event_id, m.blamed_at, m.blame_event_id
FROM promotions p JOIN outcome_metrics m ON m.promotion_id = p.id
WHERE p.repository_id = $1 AND p.status = 'merged'
ORDER BY p.merged_at;

-- name: SetReverted :exec
UPDATE outcome_metrics SET reverted_at = sqlc.narg(reverted_at), revert_event_id = sqlc.narg(revert_event_id), updated_at = now()
WHERE promotion_id = @promotion_id;

-- name: SetBlamed :exec
UPDATE outcome_metrics SET blamed_at = @blamed_at, blame_event_id = @blame_event_id, updated_at = now()
WHERE promotion_id = @promotion_id;

-- name: ListOutcomes :many
-- Each merged change, for the revert rate.
SELECT p.id, p.run_id, r.staging_name, p.pull_request_number, p.merged_at::timestamptz AS merged_at, m.reverted_at, m.blamed_at
FROM promotions p JOIN outcome_metrics m ON m.promotion_id = p.id JOIN repositories r ON r.id = p.repository_id
WHERE p.status = 'merged' AND (@repository::text = '' OR r.staging_name = @repository OR r.product_name = @repository)
ORDER BY p.merged_at;

-- name: ListShownSignals :many
-- What a person sees: every signal about tada, linked or not.
SELECT s.kind, coalesce(s.commit_sha, '')::text AS commit_sha, coalesce(s.pull_request_number, 0)::integer AS pull_request_number,
       s.occurred_at, s.link, s.link_reason, coalesce(s.author, '')::text AS author, r.staging_name, r.product_name,
       p.run_id, coalesce(p.pull_request_number, 0)::integer AS promoted_pull, p.merged_at
FROM outcome_signals s JOIN repositories r ON r.id = s.repository_id LEFT JOIN promotions p ON p.id = s.promotion_id
WHERE s.link <> 'none' AND (@repository::text = '' OR r.staging_name = @repository OR r.product_name = @repository)
ORDER BY s.occurred_at, s.id;

-- name: ListOpenGates :many
-- How often a change came to a person although a gate had failed, or without the
-- yes of the reviewer, and what the person decided. Only the last results of the
-- tree of the change count. The names are those of approvals.in_spite_of.
SELECT g.gate, count(*) AS open,
       count(*) FILTER (WHERE a.decision = 'approved') AS approved,
       count(*) FILTER (WHERE a.decision = 'rejected') AS rejected
FROM runs r
JOIN work_items w ON w.id = r.work_item_id
JOIN repositories p ON p.id = w.repository_id
JOIN LATERAL (
    SELECT s.id FROM steps s
    WHERE s.run_id = r.id AND EXISTS (SELECT FROM gate_results own WHERE own.step_id = s.id AND own.tree_hash = r.staging_tree)
    ORDER BY s.started_at DESC, s.attempt DESC LIMIT 1) last ON true
JOIN LATERAL (
    SELECT o.gate FROM gate_results o WHERE o.step_id = last.id AND o.tree_hash = r.staging_tree AND o.for_person
    UNION ALL
    SELECT CASE r.review WHEN 'blocked' THEN 'reviewer:blocked' ELSE 'reviewer:missing' END WHERE r.review IN ('blocked', 'none')
    UNION ALL
    -- The first review passed, and the second one that the tier asks for is missing.
    SELECT 'reviewer:second' WHERE r.review = 'passed' AND (r.requirements->>'reviews')::integer > coalesce((r.requirements->>'reviewed')::integer, 0)) g ON true
LEFT JOIN approvals a ON a.run_id = r.id AND a.tree_hash = r.staging_tree
WHERE r.status = 'succeeded' AND (@repository::text = '' OR p.staging_name = @repository OR p.product_name = @repository)
GROUP BY g.gate ORDER BY g.gate;

-- name: ListMergesToCompare :many
-- Merged changes of which nobody knows yet whether a person changed their code.
SELECT p.id, p.run_id, p.staging_commit, p.tree_hash, p.merge_commits, coalesce(r.base_commit, '')::text AS base_commit
FROM promotions p JOIN outcome_metrics m ON m.promotion_id = p.id JOIN runs r ON r.id = p.run_id
WHERE p.repository_id = $1 AND p.status = 'merged' AND m.code_edited IS NULL
ORDER BY p.merged_at;

-- name: SetCodeEdited :execrows
UPDATE outcome_metrics SET code_edited = @code_edited::boolean, updated_at = now() WHERE promotion_id = @promotion_id AND code_edited IS NULL;
