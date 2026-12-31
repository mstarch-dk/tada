-- What agents read of the backlog: internal/backlog/agent.go. Only from the view
-- agent_items, which has the rules.

-- name: SearchForAgent :many
-- Each word must be somewhere in what the agent could read. A match in the title
-- comes first, then what changed last.
SELECT i.number, i.title, i.type, i.state, count(*) OVER ()::integer AS total
FROM agent_items i
CROSS JOIN LATERAL (SELECT lower(concat_ws(E'\n', i.number, i.title, i.body, i.notes, i.final_summary, array_to_string(i.labels, E'\n'),
    (SELECT string_agg(c.text, E'\n') FROM item_criteria c WHERE c.item_id = i.id AND c.list = 'acceptance'))) AS text) shown
WHERE i.repository_id = @repository_id AND i.readable
  AND NOT EXISTS (SELECT FROM unnest(@words::text[]) word WHERE position(lower(word) IN shown.text) = 0)
ORDER BY (SELECT count(*) FROM unnest(@words::text[]) word WHERE position(lower(word) IN lower(i.number || ' ' || i.title)) > 0) DESC, i.updated_at DESC, i.id
LIMIT @most;

-- name: GetForAgent :one
SELECT i.id, i.number, i.title, i.type, i.state, i.body, i.labels, i.notes, i.final_summary
FROM agent_items i WHERE i.repository_id = @repository_id AND i.number = @number AND i.readable;

-- name: ListLinksForAgent :many
-- Without links to what the agent cannot read.
SELECT l.kind::text AS kind, l.outgoing::boolean AS outgoing, o.number, o.title, o.state
FROM (
    SELECT r.kind, true AS outgoing, r.other_id AS id FROM item_relations r WHERE r.item_id = @item_id
    UNION ALL
    SELECT r.kind, false, r.item_id FROM item_relations r WHERE r.other_id = @item_id
    UNION ALL
    SELECT 'parent', true, w.parent_id FROM work_items w WHERE w.id = @item_id AND w.parent_id IS NOT NULL
    UNION ALL
    SELECT 'parent', false, w.id FROM work_items w WHERE w.parent_id = @item_id
) l JOIN agent_items o ON o.id = l.id AND o.readable
ORDER BY l.kind, l.outgoing DESC, o.number;

-- name: GetParentForAgent :one
SELECT p.number, p.title, p.state, p.body FROM work_items w JOIN agent_items p ON p.id = w.parent_id AND p.decided WHERE w.id = $1;

-- name: ListBlockersForAgent :many
SELECT b.number, b.title, b.notes, b.final_summary
FROM item_relations r JOIN agent_items b ON b.id = r.other_id AND b.readable AND b.state = 'done'
WHERE r.item_id = $1 AND r.kind = 'blocked_by' ORDER BY b.updated_at DESC, b.id;

-- name: WriteNote :execrows
-- Only while the step works. The lock makes the end of the step wait, so whoever
-- reads the note afterwards has the last one.
INSERT INTO run_notes (step_id, run_id, item_id, done, decided, not_checked)
SELECT s.id, r.id, r.work_item_id, @done::text, @decided::text, @not_checked::text
FROM steps s JOIN runs r ON r.id = s.run_id
WHERE s.id = @step_id AND r.id = @run_id AND s.status = 'running' AND r.ended_at IS NULL
FOR SHARE OF s
ON CONFLICT (step_id) DO UPDATE SET done = excluded.done, decided = excluded.decided, not_checked = excluded.not_checked, written_at = now();

-- name: GetNote :one
SELECT done, decided, not_checked FROM run_notes WHERE step_id = $1;

-- name: ApproveNote :exec
-- The hash is that of the text that the approver saw, and not of the stored one.
UPDATE run_notes SET approved_sha256 = note_sha256(@done::text, @decided::text, @not_checked::text), approved_by = @person_id::uuid, approved_at = now()
WHERE step_id = @step_id AND run_id = @run_id;

-- name: ListApprovedNotes :many
-- As the view agent_items has them: not one that changed after its approval.
SELECT n.step_id, n.run_id, n.done, n.decided, n.not_checked, p.login, n.approved_at
FROM run_notes n JOIN people p ON p.id = n.approved_by
WHERE n.item_id = $1 AND n.approved_sha256 = note_sha256(n.done, n.decided, n.not_checked)
ORDER BY n.written_at, n.step_id;

-- name: FindProposal :one
-- The same proposal of a run for the same item, such as from the try before.
SELECT w.id FROM work_items w
JOIN item_relations r ON r.item_id = w.id AND r.kind = 'discovered_from' AND r.other_id = @origin
WHERE lower(w.title) = lower(@title::text)
  AND EXISTS (SELECT FROM backlog_history h JOIN actors a ON a.id = h.actor_id WHERE h.item_id = w.id AND h.field = 'created' AND a.kind = 'run')
ORDER BY w.created_at, w.id LIMIT 1;

-- name: GetItemNumber :one
SELECT number FROM work_items WHERE id = $1;

-- name: ListSimilarItems :many
-- By the stems of the words, without those like "the". Alike are two titles that
-- share most words of the shorter one, or a title whose words are nearly all in
-- the text of the other item. What is linked already is not here. At most five for
-- each item. All items are of one repository.
WITH words AS (
    SELECT w.id, w.repository_id, w.number, w.title, w.state,
           tsvector_to_array(to_tsvector('english', w.title)) AS title_words,
           tsvector_to_array(to_tsvector('english', w.title || ' ' || w.body)) AS all_words
    FROM work_items w
    WHERE w.repository_id = (SELECT i.repository_id FROM work_items i WHERE i.id = ANY (@item_ids::uuid[]) LIMIT 1)
), compared AS (
    SELECT mine.id AS item_id, o.id, o.number, o.title, o.state, cardinality(mine.title_words) AS mine_count, cardinality(o.title_words) AS other_count,
           (SELECT count(*) FROM unnest(mine.title_words) word WHERE word = ANY (o.title_words)) AS both_titles,
           (SELECT count(*) FROM unnest(mine.title_words) word WHERE word = ANY (o.all_words)) AS mine_in_other,
           (SELECT count(*) FROM unnest(o.title_words) word WHERE word = ANY (mine.all_words)) AS other_in_mine
    FROM words mine JOIN words o ON o.id <> mine.id
    WHERE mine.id = ANY (@item_ids::uuid[])
      AND NOT EXISTS (SELECT FROM item_relations r WHERE (r.item_id, r.other_id) IN ((mine.id, o.id), (o.id, mine.id)))
      AND NOT EXISTS (SELECT FROM work_items p WHERE (p.id, p.parent_id) IN ((mine.id, o.id), (o.id, mine.id)))
)
SELECT item_id, number, title, state FROM (
    SELECT *, row_number() OVER (PARTITION BY item_id ORDER BY both_titles::float8 / greatest(least(mine_count, other_count), 1) DESC,
        (mine_in_other + other_in_mine)::float8 / greatest(mine_count + other_count, 1) DESC, id DESC) AS place
    FROM compared
    WHERE both_titles >= 2 AND both_titles >= 0.6 * least(mine_count, other_count)
       OR both_titles = 1 AND mine_count = 1 AND other_count = 1
       OR mine_count >= 3 AND mine_in_other >= 0.75 * mine_count
       OR other_count >= 3 AND other_in_mine >= 0.75 * other_count
) alike WHERE place <= 5 ORDER BY item_id, place;

-- name: GetPlannerRun :one
SELECT body, coalesce(settings->>'pipeline', '')::text AS pipeline FROM runs WHERE id = $1;

-- name: FindOpenPlan :one
-- The epic that an agent planned from a specification, as long as it or a draft
-- in it is open. It is found without its run, which is deleted some day.
SELECT e.id, e.number FROM item_relations l JOIN work_items e ON e.id = l.item_id
WHERE l.kind = 'discovered_from' AND l.other_id = @specification AND @label::text = ANY (e.labels)
  AND (e.state NOT IN ('done', 'declined') OR EXISTS (SELECT FROM work_items c WHERE c.parent_id = e.id AND c.state = 'draft'))
  AND EXISTS (SELECT FROM backlog_history h JOIN actors a ON a.id = h.actor_id WHERE h.item_id = e.id AND h.field = 'created' AND a.kind = 'run')
ORDER BY e.created_at, e.id LIMIT 1;

-- name: GetPlanOfRun :one
-- The epic is what the run made and linked to its specification.
SELECT e.id, e.number, e.body, (SELECT count(*) FROM work_items c WHERE c.parent_id = e.id AND c.state <> 'declined') AS items
FROM backlog_history h JOIN actors a ON a.id = h.actor_id JOIN work_items e ON e.id = h.item_id
WHERE a.run_id = @run_id AND h.field = 'created'
  AND EXISTS (SELECT FROM backlog_history l WHERE l.item_id = e.id AND l.field = 'discovered_from' AND l.actor_id = h.actor_id)
LIMIT 1;

-- name: ListPlannedItems :many
-- In the order in which they were made, which is that of the plan.
SELECT id FROM work_items WHERE parent_id = @epic ORDER BY length(number), number;

-- name: IsPlanTouched :one
-- Whether anybody else than the run has changed what is in the epic, or what the
-- run made, also when it is in the epic no longer.
SELECT EXISTS (SELECT FROM backlog_history h JOIN actors a ON a.id = h.actor_id JOIN work_items w ON w.id = h.item_id
WHERE (w.parent_id = @epic OR w.id IN (SELECT c.item_id FROM backlog_history c JOIN actors r ON r.id = c.actor_id WHERE r.run_id = @run_id::uuid AND c.field = 'created'))
  AND a.run_id IS DISTINCT FROM @run_id::uuid);

-- name: IsPlannedWithoutCriteria :one
-- Only a planner puts an item of an agent into an epic. A person who moves it
-- elsewhere does not make it finished.
SELECT (EXISTS (SELECT FROM backlog_history h JOIN actors a ON a.id = h.actor_id WHERE h.item_id = @id AND h.field = 'parent' AND a.kind = 'run')
   AND NOT EXISTS (SELECT FROM item_criteria c WHERE c.item_id = @id AND c.list = 'acceptance'))::boolean AS unfinished;

-- name: GetLastRunForAgent :one
-- How the last run on an item ended, only in values of tada: no reason, because
-- it can have words of an agent or of the repository. Without runs that only
-- planned, and follow-ups that left their pull request as it was. What became of
-- the change is as in ListRuns (overview.sql).
SELECT r.id, r.status, coalesce(r.end_kind, '')::text AS end_kind, r.too_hard, coalesce(r.review, '')::text AS review,
       coalesce((SELECT a.reason FROM agent_runs a JOIN steps s ON s.id = a.step_id WHERE s.run_id = r.id ORDER BY s.started_at DESC, s.id DESC LIMIT 1), '')::text AS agent_end,
       (CASE
           WHEN r.staging_tree IS NULL OR r.status <> 'succeeded' THEN ''
           WHEN promotion.status = 'merged' THEN 'merged'
           WHEN starts_with(r.withdrawn_reason, @rejected::text) OR a.decision = 'rejected' THEN 'rejected'
           WHEN r.withdrawn_reason = @closed::text THEN 'closed'
           WHEN r.withdrawn_at IS NOT NULL THEN 'withdrawn'
           ELSE 'undecided' END)::text AS change
FROM runs r
LEFT JOIN approvals a ON a.run_id = r.id AND a.tree_hash = r.staging_tree
LEFT JOIN LATERAL (SELECT m.status FROM promotions m WHERE m.run_id = r.id ORDER BY m.created_at DESC, m.id DESC LIMIT 1) promotion ON true
WHERE r.work_item_id = @item_id AND r.ended_at IS NOT NULL AND coalesce(r.settings->>'pipeline', '') NOT IN ('planner', 'rework')
  AND (r.staging_tree IS NOT NULL OR NOT EXISTS (SELECT FROM pull_followups f WHERE f.run_id = r.id))
ORDER BY r.created_at DESC, r.id DESC LIMIT 1;

-- name: ListFailedGatesForAgent :many
-- Of the last checks of a run. Without the summary, which can have text of the repository.
SELECT g.gate, g.outcome FROM gate_results g
WHERE g.outcome IN ('failed', 'error') AND g.step_id = (
    SELECT s.id FROM steps s WHERE s.run_id = @run_id AND EXISTS (SELECT FROM gate_results own WHERE own.step_id = s.id)
    ORDER BY s.started_at DESC, s.attempt DESC LIMIT 1)
ORDER BY g.created_at, g.id;

-- name: GetLastRejectionForAgent :one
-- What the person wrote who last rejected a change of an item in tada. older: a
-- text that the run got has changed since. hidden: agents of the repository get
-- only what is marked as public, and nobody marked this.
SELECT r.id AS run_id, substr(r.withdrawn_reason, length(@rejected::text) + 1)::text AS reason,
       (r.title <> w.title OR r.body <> w.body OR EXISTS (
           SELECT FROM backlog_history h WHERE h.item_id = w.id AND h.field LIKE 'acceptance.%' AND h.recorded_at > r.created_at
             AND h.before->>'text' IS DISTINCT FROM h.after->>'text'))::boolean AS older,
       (w.repository_id IN (SELECT o.repository_id FROM only_public_items o))::boolean AS hidden
FROM runs r JOIN work_items w ON w.id = r.work_item_id
WHERE r.work_item_id = @item_id AND starts_with(r.withdrawn_reason, @rejected::text)
ORDER BY r.withdrawn_at DESC, r.id DESC LIMIT 1;
