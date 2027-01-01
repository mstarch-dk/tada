-- Starting released items (ADR-0038), and giving one back that needs an answer.

-- name: ListStartableItems :many
-- The most important first, in the order of ListItems. Whoever starts one looks
-- again with IsItemStartable, once nobody can change it any more.
SELECT w.id, w.repository_id, p.start_settings, (coalesce(p.start_settings->>'gateway_mode', 'live') NOT IN ('fake', 'replay'))::boolean AS paid,
       can_become_pull(p.start_settings)::boolean AS can_become_pull, (p.side_by_side_at IS NOT NULL)::boolean AS side_by_side,
       (SELECT count(*) FROM open_changes o WHERE o.repository_id = p.id) AS open_changes
FROM item_readiness r
JOIN work_items w ON w.id = r.item_id
JOIN repositories p ON p.id = w.repository_id
LEFT JOIN work_items up ON up.id = w.parent_id
WHERE r.startable AND p.start_settings IS NOT NULL AND p.paused_at IS NULL AND w.id <> ALL (@skip::uuid[])
ORDER BY CASE w.priority WHEN 'high' THEN 1 WHEN 'low' THEN 3 ELSE 2 END, w.rank NULLS LAST,
    CASE WHEN w.planned IS NULL THEN w.created_at ELSE coalesce(up.created_at, w.created_at) END, (w.planned->>'place')::float8 NULLS FIRST, w.created_at, w.id
LIMIT 100;

-- name: IsItemStartable :one
SELECT startable::boolean FROM item_readiness WHERE item_id = $1;

-- name: GetReleaser :one
-- With the roles of now, and not those of the release.
SELECT p.id, p.login, w.release_mode::text AS mode, ARRAY(SELECT b.role FROM role_bindings b WHERE b.person_id = p.id)::text[] AS roles
FROM work_items w JOIN people p ON p.id = w.released_by
WHERE w.id = $1;

-- name: ListOpenRequestsOfItem :many
-- What the item waits for and nobody has answered with yes.
SELECT q.number FROM item_waits i JOIN requests q ON q.id = i.request_id
WHERE i.item_id = $1 AND q.answer IS DISTINCT FROM 'yes' ORDER BY q.number;

-- name: ListAnswersForAgent :many
-- The decisions of people about an item: those that it waited for, and those
-- that are only about it.
SELECT q.question, q.answer::text AS answer, q.answer_reason::text AS reason FROM requests q
WHERE q.answer IN ('yes', 'no')
  AND (q.item_id = @item_id::uuid OR EXISTS (SELECT FROM item_waits i WHERE i.item_id = @item_id::uuid AND i.request_id = q.id))
ORDER BY q.number;

-- name: ListReleasedChildren :many
SELECT * FROM work_items WHERE parent_id = $1 AND released_at IS NOT NULL ORDER BY id FOR UPDATE;

-- name: ListReleasedOfOtherTypes :many
SELECT * FROM work_items WHERE repository_id = $1 AND released_at IS NOT NULL AND release_type <> ALL (@types::text[]) ORDER BY id FOR UPDATE;

-- name: GiveItemBack :execrows
-- After a run that waits for an answer. The item keeps its release.
UPDATE work_items w SET state = 'ready', updated_at = now()
FROM runs r
WHERE r.id = $1 AND w.id = r.work_item_id AND w.state = 'in_progress'
  AND EXISTS (SELECT FROM actors a WHERE a.id = w.taken_by AND a.kind = 'tada');

-- name: GetStartSettings :one
SELECT p.start_settings, p.data_level, p.real_model_in_work, p.paused_at, p.paused_reason, c.paused_at AS all_paused_at, c.paused_reason AS all_paused_reason, p.product_name
FROM repositories p, run_controls c WHERE p.id = $1;

-- name: SetStartSettings :execrows
UPDATE repositories SET start_settings = sqlc.narg(settings)::jsonb WHERE id = @id;

-- name: GetActiveRunOfItem :one
-- The run whose mode can still change something. An item has at most one.
SELECT r.id, r.status, coalesce(r.mode, '')::text AS mode, coalesce(r.review_policy, '')::text AS review_policy, (r.review_skipped_at IS NOT NULL)::boolean AS review_skipped, r.settings, r.work_type,
       EXISTS (SELECT FROM review_rounds d WHERE d.run_id = r.id)::boolean AS is_round
FROM runs r
WHERE r.work_item_id = $1 AND r.status IN ('queued', 'running', 'waiting') ORDER BY r.id DESC LIMIT 1 FOR UPDATE;

-- name: SetModeOfRun :exec
UPDATE runs SET mode = @mode::text WHERE id = @id;

-- name: SetModeOfRelease :exec
UPDATE work_items SET release_mode = @mode::text WHERE id = @id;

-- name: GetDefaultMode :one
SELECT default_mode FROM backlogs WHERE repository_id = $1;

-- name: GetDefaultReview :one
SELECT review_policy FROM backlogs WHERE repository_id = $1;

-- name: SetReviewOfItem :exec
-- What somebody chose for the item. Empty: nobody does any more.
UPDATE work_items SET review_policy = nullif(@policy::text, '') WHERE id = @id;

-- name: SetReviewOfRelease :exec
UPDATE work_items SET release_review = @policy::text, release_review_from = @decided_by::text WHERE id = @id;

-- name: SetReviewOfRun :exec
UPDATE runs SET review_policy = @policy::text, review_from = @decided_by::text WHERE id = @id;

-- name: GetReviewSettings :one
-- Everything that decides about the review of an item.
SELECT w.labels, coalesce(w.review_policy, '')::text AS chosen, (w.released_at IS NOT NULL)::boolean AS released,
       coalesce(w.release_review, '')::text AS release_review, coalesce(w.release_review_from, '')::text AS release_review_from,
       b.review_policy, b.review_rules, coalesce(w.review_askers, '')::text AS item_askers, coalesce(w.release_type, '')::text AS release_type,
       coalesce(b.review_askers, '')::text AS repository_askers, b.review_asker_rules, c.review_askers
FROM work_items w JOIN backlogs b ON b.repository_id = w.repository_id, run_controls c WHERE w.id = $1;

-- name: SetAskersOfItem :exec
UPDATE work_items SET review_askers = nullif(@askers::text, '') WHERE id = @id;

-- name: SetAskers :exec
-- Of the installation. Whoever calls this holds the row.
UPDATE run_controls SET review_askers = @askers::text;

-- name: LockReviewOfRun :one
-- Nobody changes the policy while a run decides whether a review is due.
SELECT coalesce(review_policy, '')::text FROM runs WHERE id = $1 FOR UPDATE;

-- name: SetReviewSkipped :exec
UPDATE runs SET review_skipped_at = CASE WHEN @skipped::boolean THEN now() END WHERE id = @id;
