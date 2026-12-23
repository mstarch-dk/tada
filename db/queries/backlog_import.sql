-- The import of a backlog that began in Backlog.md: internal/backlogimport. It
-- sets what the other writes leave to the database: numbers, times and authors.
-- A name that tada does not know stays a text; NULL is somebody whom nobody named.

-- name: ImportMilestone :one
INSERT INTO milestones (repository_id, key, title, due_date, archived_at)
VALUES (@repository_id, @key, @title, @due_date, CASE WHEN @archived::boolean THEN now() END) RETURNING id;

-- name: ImportItem :one
INSERT INTO work_items (repository_id, number, type, state, title, body, parent_id, milestone_id, for_person, labels, priority, rank, due_date,
    plan, notes, final_summary, "references", documentation, decisions, changed_files, decline_reason, created_at, updated_at)
VALUES (@repository_id, @number, @type, @state, @title, @body, @parent_id, @milestone_id, @for_person, @labels, @priority, @rank, @due_date,
    @plan, @notes, @final_summary, @references_, @documentation, @decisions, @changed_files, @decline_reason, @created_at, @updated_at)
RETURNING id;

-- name: ImportQuestion :exec
INSERT INTO item_questions (item_id, number, text, asked_by, asked_at, answer, answered_by, answered_at)
VALUES (@item_id, @number, @text, actor_id('imported', NULL, NULL, sqlc.narg(asked_by)::text), @asked_at, sqlc.narg(answer),
    CASE WHEN sqlc.narg(answer)::text IS NOT NULL THEN actor_id('imported', NULL, NULL, sqlc.narg(answered_by)::text) END, sqlc.narg(answered_at));

-- name: ImportComment :exec
INSERT INTO item_comments (item_id, number, text, author, created_at)
VALUES (@item_id, @number, @text, actor_id('imported', NULL, NULL, sqlc.narg(author)::text), @created_at);

-- name: ImportHistory :exec
INSERT INTO backlog_history (repository_id, item_id, field, before, after, actor_id, occurred_at, imported)
VALUES (@repository_id, @item_id, @field, @before, @after, actor_id('imported', NULL, NULL, sqlc.narg(actor)::text), @occurred_at, true);

-- name: ListUsedNumbers :many
-- Also those of deleted items.
SELECT number FROM item_numbers WHERE repository_id = $1;
