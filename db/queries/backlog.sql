-- The shared backlog: internal/backlog, which has the rules. Triggers write the
-- history, count the versions and refuse circles.

-- name: ActAs :exec
-- Who makes the changes of this transaction. For the history.
SELECT act_as(@kind::text, sqlc.narg(person_id)::uuid, sqlc.narg(run_id)::uuid, sqlc.narg(name)::text);

-- name: FindRepositories :many
-- By the name on staging, or else by the one on a product host, which writes names
-- in any case. Several if two hosts have that name.
SELECT id, staging_name, product_name FROM repositories r WHERE lower(r.staging_name) = lower(@name::text)
   OR lower(r.product_name) = lower(@name::text) AND NOT EXISTS (SELECT FROM repositories s WHERE lower(s.staging_name) = lower(@name::text));

-- name: LockBacklog :one
-- Whoever writes in a backlog takes this first, so that nobody waits for a lock
-- of somebody who waits for them.
SELECT * FROM backlogs WHERE repository_id = $1 FOR NO KEY UPDATE;

-- name: GetBacklog :one
SELECT * FROM backlogs WHERE repository_id = $1;

-- name: UpdateBacklog :exec
UPDATE backlogs SET item_prefix = $2, done_defaults = $3, default_mode = $4, review_policy = $5, review_rules = $6, review_askers = $7, review_asker_rules = $8 WHERE repository_id = $1;

-- name: InsertItem :one
INSERT INTO work_items (repository_id, state, title, body, created_by) VALUES ($1, 'draft', $2, '', $3) RETURNING id;

-- name: FindItem :one
SELECT id FROM work_items WHERE repository_id = $1 AND number = $2;

-- name: GetItemRepository :one
SELECT repository_id FROM work_items WHERE id = $1;

-- name: LockItem :one
SELECT * FROM work_items WHERE id = $1 FOR UPDATE;

-- name: UpdateItem :exec
-- Always, so that a change of a list counts the version too.
UPDATE work_items SET state = @state, type = @type, title = @title, body = @body, parent_id = @parent_id, milestone_id = @milestone_id,
    for_person = @for_person, public = @public, labels = @labels, priority = @priority, rank = @rank, due_date = @due_date,
    plan = @plan, notes = @notes, final_summary = @final_summary, "references" = @references_, documentation = @documentation,
    decisions = @decisions, changed_files = @changed_files, decline_reason = @decline_reason,
    released_at = @released_at, released_by = @released_by, release_type = @release_type, release_mode = @release_mode
WHERE id = @id;

-- name: TouchItem :exec
UPDATE work_items SET updated_at = now() WHERE id = $1;

-- name: TakeItem :exec
UPDATE work_items SET state = 'in_progress', taken_by = current_actor(), taken_at = now(),
    released_at = NULL, released_by = NULL, release_type = NULL, release_mode = NULL
WHERE id = $1;

-- name: DeleteItem :exec
SELECT delete_work_item(@id::uuid, @person_id::uuid, @service::text);

-- name: GetActor :one
SELECT a.kind, a.person_id, a.run_id, coalesce(a.name, '')::text AS name, coalesce(p.login, '')::text AS login
FROM actors a LEFT JOIN people p ON p.id = a.person_id WHERE a.id = $1;

-- name: AddRelation :exec
INSERT INTO item_relations (repository_id, item_id, kind, other_id) VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING;

-- name: RemoveRelation :execrows
DELETE FROM item_relations
WHERE kind = @kind AND (item_id = @item_id AND other_id = @other_id
   OR kind = 'related' AND item_id = @other_id AND other_id = @item_id);

-- name: ListRelations :many
-- In both directions, which outgoing tells apart.
SELECT r.kind, true AS outgoing, o.id, o.number, o.title, o.state FROM item_relations r JOIN work_items o ON o.id = r.other_id WHERE r.item_id = $1
UNION ALL
SELECT r.kind, false, o.id, o.number, o.title, o.state FROM item_relations r JOIN work_items o ON o.id = r.item_id WHERE r.other_id = $1
UNION ALL
SELECT 'parent', true, o.id, o.number, o.title, o.state FROM work_items w JOIN work_items o ON o.id = w.parent_id WHERE w.id = $1
UNION ALL
SELECT 'parent', false, o.id, o.number, o.title, o.state FROM work_items o WHERE o.parent_id = $1
ORDER BY 1, 2, 4;

-- name: AddAssignee :exec
INSERT INTO item_assignees (item_id, person_id, name) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING;

-- name: RemoveAssignee :exec
DELETE FROM item_assignees WHERE item_id = $1 AND person_id IS NOT DISTINCT FROM $2 AND name IS NOT DISTINCT FROM $3;

-- name: ListAssignees :many
SELECT a.person_id, a.name, coalesce(p.login, a.name)::text AS shown
FROM item_assignees a LEFT JOIN people p ON p.id = a.person_id WHERE a.item_id = $1 ORDER BY 3;

-- name: FindPeopleByLogin :many
SELECT id FROM people WHERE login = $1 LIMIT 2;

-- name: ListCriteria :many
SELECT list, number, text, met FROM item_criteria WHERE item_id = $1 ORDER BY list, number;

-- name: GetReleaseType :one
-- The type that a person confirmed, or nothing.
SELECT coalesce(release_type, '')::text AS release_type FROM work_items WHERE id = $1;

-- name: SetCriterion :exec
INSERT INTO item_criteria (item_id, list, number, text, met) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (item_id, list, number) DO UPDATE SET text = EXCLUDED.text, met = EXCLUDED.met;

-- name: RemoveCriterion :exec
DELETE FROM item_criteria WHERE item_id = $1 AND list = $2 AND number = $3;

-- name: AddQuestion :exec
INSERT INTO item_questions (item_id, number, text, asked_by)
SELECT @item_id, 1 + coalesce(max(number), 0), @text, current_actor() FROM item_questions WHERE item_id = @item_id;

-- name: AnswerQuestion :execrows
-- Also again: the history keeps the answer before.
UPDATE item_questions SET answer = @answer::text, answered_by = current_actor(), answered_at = now() WHERE item_id = @item_id AND number = @number;

-- name: ListQuestions :many
SELECT q.number, q.text, q.asked_at, a.kind AS asked_kind, coalesce(ap.login, '')::text AS asked_login, coalesce(a.name, '')::text AS asked_name, a.run_id AS asked_run,
       q.answer, q.answered_at, coalesce(b.kind, '')::text AS answered_kind, coalesce(bp.login, '')::text AS answered_login, coalesce(b.name, '')::text AS answered_name, b.run_id AS answered_run
FROM item_questions q
JOIN actors a ON a.id = q.asked_by LEFT JOIN people ap ON ap.id = a.person_id
LEFT JOIN actors b ON b.id = q.answered_by LEFT JOIN people bp ON bp.id = b.person_id
WHERE q.item_id = $1 ORDER BY q.number;

-- name: AddComment :exec
INSERT INTO item_comments (item_id, number, text, author)
SELECT @item_id, 1 + coalesce(max(number), 0), @text, current_actor() FROM item_comments WHERE item_id = @item_id;

-- name: ListComments :many
SELECT c.number, c.text, c.created_at, a.kind, coalesce(p.login, '')::text AS login, coalesce(a.name, '')::text AS name, a.run_id
FROM item_comments c JOIN actors a ON a.id = c.author LEFT JOIN people p ON p.id = a.person_id
WHERE c.item_id = $1 ORDER BY c.number;

-- name: ListHistory :many
-- Of an item, a request, a milestone, or the settings of a repository.
SELECT h.id, h.field, h.before, h.after, h.occurred_at, h.imported, a.kind, coalesce(p.login, '')::text AS login, coalesce(a.name, '')::text AS name, a.run_id
FROM backlog_history h JOIN actors a ON a.id = h.actor_id LEFT JOIN people p ON p.id = a.person_id
WHERE h.item_id = sqlc.narg(item_id)::uuid OR h.request_id = sqlc.narg(request_id)::uuid OR h.milestone_id = sqlc.narg(milestone_id)::uuid
   OR (h.repository_id = sqlc.narg(settings_of)::uuid AND num_nonnulls(h.item_id, h.request_id, h.milestone_id) = 0)
ORDER BY h.occurred_at, h.id;

-- name: ListItems :many
-- In the order in which they should be done. A missing priority counts as medium.
SELECT w.id, w.repository_id, w.number, w.version, w.title, w.type, w.state, w.priority, w.rank, w.due_date, w.for_person, w.public, w.labels,
       w.created_at, w.updated_at, w.released_at, w.release_type, w.release_mode, w.review_policy, w.review_askers, w.release_review, w.release_review_from, w.decline_reason, w.taken_at,
       coalesce(m.key, '')::text AS milestone, coalesce(up.number, '')::text AS parent,
       coalesce(t.kind, '')::text AS taken_kind, coalesce(tp.login, '')::text AS taken_login, coalesce(t.name, '')::text AS taken_name, t.run_id AS taken_run,
       ARRAY(SELECT coalesce(ap.login, a.name) FROM item_assignees a LEFT JOIN people ap ON ap.id = a.person_id WHERE a.item_id = w.id ORDER BY 1)::text[] AS assignees,
       (SELECT count(*) FROM item_criteria c WHERE c.item_id = w.id AND c.list = 'acceptance')::integer AS criteria,
       (SELECT count(*) FROM item_criteria c WHERE c.item_id = w.id AND c.list = 'acceptance' AND c.met)::integer AS criteria_met,
       (SELECT count(*) FROM item_questions q WHERE q.item_id = w.id AND q.answer IS NULL)::integer AS open_questions,
       ARRAY(SELECT b.number FROM item_relations l JOIN work_items b ON b.id = l.other_id
             WHERE l.item_id = w.id AND l.kind = 'blocked_by' AND b.state <> 'done' ORDER BY b.created_at, b.id)::text[] AS blockers,
       ARRAY(SELECT b.number FROM item_relations l JOIN work_items b ON b.id = l.other_id
             WHERE l.item_id = w.id AND l.kind = 'blocked_by' AND b.state = 'done' ORDER BY b.created_at, b.id)::text[] AS finished_blockers,
       ARRAY(SELECT q.number FROM item_waits i JOIN requests q ON q.id = i.request_id
             WHERE i.item_id = w.id AND q.answer IS DISTINCT FROM 'yes' ORDER BY 1)::integer[] AS waits_for,
       r.children, r.blocked::boolean AS blocked, r.ready::boolean AS ready, r.startable::boolean AS startable
FROM work_items w
JOIN item_readiness r ON r.item_id = w.id
LEFT JOIN milestones m ON m.id = w.milestone_id
LEFT JOIN work_items up ON up.id = w.parent_id
LEFT JOIN actors t ON t.id = w.taken_by LEFT JOIN people tp ON tp.id = t.person_id
WHERE w.repository_id = @repository_id
  AND (sqlc.narg(id)::uuid IS NULL OR w.id = sqlc.narg(id)::uuid)
  AND (cardinality(@states::text[]) = 0 OR w.state = ANY (@states::text[]))
  AND (cardinality(@types::text[]) = 0 OR w.type = ANY (@types::text[]))
  AND (cardinality(@priorities::text[]) = 0 OR coalesce(w.priority, 'medium') = ANY (@priorities::text[]))
  AND w.labels @> @with_labels::text[]
  AND (@milestone::text = '' OR m.key = @milestone::text OR m.title = @milestone::text)
  AND (@parent::text = '' OR up.number = @parent::text)
  AND (@assignee::text = '' OR EXISTS (SELECT FROM item_assignees a LEFT JOIN people ap ON ap.id = a.person_id
       WHERE a.item_id = w.id AND lower(coalesce(ap.login, a.name)) = lower(@assignee::text)))
  -- An assistant has the login of its person.
  AND (@taken_by::text = '' OR lower(coalesce(tp.login, t.name, t.kind)) = lower(@taken_by::text))
  -- Whoever was assigned before their first login is there by name.
  AND (sqlc.narg(mine_of)::uuid IS NULL OR t.person_id = sqlc.narg(mine_of)::uuid OR EXISTS (SELECT FROM item_assignees a
       WHERE a.item_id = w.id AND (a.person_id = sqlc.narg(mine_of)::uuid OR lower(a.name) = lower(@mine_login::text))))
  AND (NOT @only_ready::boolean OR r.ready)
  AND (NOT @only_blocked::boolean OR r.blocked)
  AND (NOT @only_startable::boolean OR r.startable)
  AND (NOT @only_questions::boolean OR EXISTS (SELECT FROM item_questions q WHERE q.item_id = w.id AND q.answer IS NULL))
  AND (sqlc.narg(for_person)::boolean IS NULL OR w.for_person = sqlc.narg(for_person)::boolean)
  AND (@search::text = '' OR position(lower(@search::text) IN lower(concat_ws(E'\n', w.number, w.title, w.body, w.plan, w.notes, w.final_summary,
         array_to_string(w.labels, E'\n'), array_to_string(w."references", E'\n'), array_to_string(w.documentation, E'\n'),
         array_to_string(w.decisions, E'\n'), array_to_string(w.changed_files, E'\n')))) > 0
       OR EXISTS (SELECT FROM item_criteria c WHERE c.item_id = w.id AND position(lower(@search::text) IN lower(c.text)) > 0)
       OR EXISTS (SELECT FROM item_comments c WHERE c.item_id = w.id AND position(lower(@search::text) IN lower(c.text)) > 0)
       OR EXISTS (SELECT FROM item_questions q WHERE q.item_id = w.id AND position(lower(@search::text) IN lower(concat_ws(E'\n', q.text, q.answer))) > 0))
ORDER BY CASE w.priority WHEN 'high' THEN 1 WHEN 'low' THEN 3 ELSE 2 END, w.rank NULLS LAST,
    -- The items of a plan stand together, in its order.
    CASE WHEN w.planned IS NULL THEN w.created_at ELSE coalesce(up.created_at, w.created_at) END, (w.planned->>'place')::float8 NULLS FIRST, w.created_at, w.id;

-- name: GetItemTexts :one
SELECT body, plan, notes, final_summary, "references", documentation, decisions, changed_files, source_url FROM work_items WHERE id = $1;

-- name: ListBlockers :many
-- What holds back the open items of a repository: items, and requests without a yes.
SELECT r.item_id, r.other_id AS blocker_id, b.state AS blocker_state
FROM item_relations r JOIN work_items w ON w.id = r.item_id JOIN work_items b ON b.id = r.other_id
WHERE r.repository_id = $1 AND r.kind = 'blocked_by' AND w.state NOT IN ('done', 'declined') AND b.state <> 'done'
UNION ALL
SELECT i.item_id, i.request_id, 'request'
FROM item_waits i JOIN requests q ON q.id = i.request_id
WHERE i.repository_id = $1 AND q.answer IS DISTINCT FROM 'yes';

-- name: FindMilestone :one
SELECT * FROM milestones WHERE repository_id = @repository_id AND (key = @name::text OR title = @name::text)
ORDER BY (key = @name::text) DESC, archived_at IS NOT NULL, key LIMIT 1;

-- name: InsertMilestone :one
INSERT INTO milestones (repository_id, key, title, body, due_date)
SELECT @repository_id, 'm-' || 1 + coalesce((SELECT max(substring(key FROM 3)::bigint) FROM milestones WHERE repository_id = @repository_id), -1), @title, @body, @due_date
RETURNING *;

-- name: LockMilestone :one
SELECT * FROM milestones WHERE id = $1 FOR UPDATE;

-- name: UpdateMilestone :exec
UPDATE milestones SET title = $2, body = $3, due_date = $4, archived_at = $5 WHERE id = $1;

-- name: GetMilestoneRepository :one
SELECT repository_id FROM milestones WHERE id = $1;

-- name: ListMilestones :many
SELECT sqlc.embed(m), count(w.id)::integer AS items, (count(w.id) FILTER (WHERE w.state = 'done'))::integer AS done
FROM milestones m LEFT JOIN work_items w ON w.milestone_id = m.id
WHERE m.repository_id = $1 GROUP BY m.id ORDER BY substring(m.key FROM 3)::bigint;

-- name: FindSameRequest :one
-- One for the whole repository answers it for an item too.
SELECT * FROM requests WHERE repository_id = @repository_id AND question = @question AND (item_id IS NULL OR item_id = sqlc.narg(item_id)::uuid)
ORDER BY item_id NULLS FIRST LIMIT 1;

-- name: InsertRequest :one
INSERT INTO requests (repository_id, number, question, reason, item_id, widens, asked_by)
SELECT @repository_id, 1 + coalesce(max(number), 0), @question, @reason, sqlc.narg(item_id)::uuid, @widens, current_actor()
FROM requests WHERE repository_id = @repository_id
RETURNING *;

-- name: SetRequestWidens :exec
UPDATE requests SET widens = true WHERE id = $1;

-- name: GetRequestRepository :one
SELECT repository_id FROM requests WHERE id = $1;

-- name: LockRequest :one
SELECT * FROM requests WHERE id = $1 FOR UPDATE;

-- name: FindRequest :one
SELECT * FROM requests WHERE repository_id = $1 AND number = $2;

-- name: SetAnswer :exec
UPDATE requests SET answer = @answer::text, answered_by = @answered_by, answered_at = now(), answer_reason = @answer_reason::text WHERE id = @id;

-- name: AddWait :execrows
INSERT INTO item_waits (repository_id, item_id, request_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING;

-- name: RemoveWait :execrows
DELETE FROM item_waits WHERE item_id = $1 AND request_id = $2;

-- name: ListRequests :many
SELECT sqlc.embed(q), coalesce(s.number, '')::text AS scope, coalesce(ab.login, '')::text AS answered_login,
       a.kind AS asked_kind, coalesce(p.login, '')::text AS asked_login, coalesce(a.name, '')::text AS asked_name, a.run_id AS asked_run,
       ARRAY(SELECT w.number FROM item_waits i JOIN work_items w ON w.id = i.item_id WHERE i.request_id = q.id ORDER BY 1)::text[] AS waiting
FROM requests q
JOIN actors a ON a.id = q.asked_by LEFT JOIN people p ON p.id = a.person_id
LEFT JOIN people ab ON ab.id = q.answered_by
LEFT JOIN work_items s ON s.id = q.item_id
WHERE q.repository_id = @repository_id
  AND (sqlc.narg(id)::uuid IS NULL OR q.id = sqlc.narg(id)::uuid)
  AND (sqlc.narg(waiting_item)::uuid IS NULL OR EXISTS (SELECT FROM item_waits i WHERE i.request_id = q.id AND i.item_id = sqlc.narg(waiting_item)::uuid))
  AND (NOT @only_open::boolean OR q.answer IS NULL OR q.answer = 'withdrawn')
ORDER BY q.number;

-- name: GetRunItem :one
SELECT w.id, w.repository_id, w.number, (r.ended_at IS NULL)::boolean AS active FROM runs r JOIN work_items w ON w.id = r.work_item_id WHERE r.id = $1;

-- name: CountItemsOfRun :one
SELECT count(*) FROM backlog_history h JOIN actors a ON a.id = h.actor_id WHERE a.run_id = $1 AND h.field = 'created' AND h.item_id IS NOT NULL;

-- name: SetRelease :exec
UPDATE work_items SET state = $2, released_at = $3, released_by = $4, release_type = $5, release_mode = $6 WHERE id = $1;
