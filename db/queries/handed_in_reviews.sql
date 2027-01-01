-- The review of a person's own assistant (TASK-21.37): advice for the approver. Only
-- internal/review uses these, in the service api.

-- name: GetChangeToAdviseOn :one
-- Call LockChange first, so that nobody decides in between.
SELECT r.work_item_id, w.repository_id, coalesce(r.staging_tree, '')::text AS tree,
       (r.status = 'succeeded' AND r.staging_tree IS NOT NULL AND r.withdrawn_at IS NULL
           AND NOT EXISTS (SELECT FROM approvals a WHERE a.run_id = r.id)
           AND NOT EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id))::boolean AS waits,
       (SELECT count(*) FROM handed_in_reviews h WHERE h.run_id = r.id)::integer AS handed_in
FROM runs r JOIN work_items w ON w.id = r.work_item_id WHERE r.id = $1;

-- name: CreateHandedInReview :exec
INSERT INTO handed_in_reviews (run_id, tree_hash, person_id, assistant, summary, findings, not_checked)
VALUES (@run_id, @tree_hash, @person_id, nullif(@assistant::text, ''), @summary, @findings, @not_checked);

-- name: ListHandedInReviews :many
-- The newest of each assistant for one tree, the newest first.
SELECT h.* FROM (
    SELECT DISTINCT ON (h.person_id, h.assistant) h.*, p.login
    FROM handed_in_reviews h JOIN people p ON p.id = h.person_id
    WHERE h.run_id = @run_id AND h.tree_hash = @tree_hash
    ORDER BY h.person_id, h.assistant, h.created_at DESC, h.id DESC
) h ORDER BY h.created_at DESC, h.id DESC;
