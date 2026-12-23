-- Plans and their rounds: internal/backlog/rework.go. Whoever writes holds the
-- row of the backlog.

-- name: GetWorkItem :one
SELECT * FROM work_items WHERE id = $1;

-- name: GetPlan :one
SELECT * FROM plans WHERE epic_id = $1;

-- name: SavePlan :exec
INSERT INTO plans (epic_id, specification_id, specification, not_covered, noted, faults, head) VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (epic_id) DO UPDATE SET specification = excluded.specification, not_covered = excluded.not_covered, noted = excluded.noted,
    faults = excluded.faults, head = excluded.head;

-- name: SetPlanned :exec
UPDATE work_items SET planned = $2 WHERE id = $1;

-- name: ApprovePlan :execrows
UPDATE plans SET approved_at = now(), approved_by = $2 WHERE epic_id = $1 AND approved_at IS NULL;

-- name: FindSpecification :one
-- Of the epic of a plan. Only a run makes both the epic and this link.
SELECT s.id, coalesce((SELECT r.body FROM runs r WHERE r.id = a.run_id), s.body)::text AS planned_body
FROM backlog_history h JOIN actors a ON a.id = h.actor_id JOIN work_items e ON e.id = h.item_id
JOIN backlog_history l ON l.item_id = e.id AND l.field = 'discovered_from' AND l.actor_id = h.actor_id AND l.after IS NOT NULL
JOIN work_items s ON s.repository_id = e.repository_id AND s.number = l.after #>> '{}'
WHERE e.id = @epic AND h.field = 'created' AND a.kind = 'run' AND @label::text = ANY (e.labels)
ORDER BY l.id LIMIT 1;

-- name: ListPlanItems :many
-- In the order of the plan, also what was declined. What people put into the epic
-- comes last. by_people counts their changes, so that an agent can say which
-- state of the item it has read.
SELECT w.id, w.number, w.title, w.body, w.state, w.version, w.for_person, w.planned,
       (SELECT count(*) FROM work_items c WHERE c.parent_id = w.id)::integer AS children,
       (SELECT count(*) FROM backlog_history h JOIN actors a ON a.id = h.actor_id WHERE h.item_id = w.id AND a.kind NOT IN ('run', 'tada'))::integer AS by_people
FROM work_items w WHERE w.parent_id = @epic
ORDER BY (w.planned->>'place')::float8 NULLS LAST, length(w.number), w.number;

-- name: CountChangesByPeople :one
SELECT count(*)::integer FROM backlog_history h JOIN actors a ON a.id = h.actor_id WHERE h.item_id = $1 AND a.kind NOT IN ('run', 'tada');

-- name: ListPlanCriteria :many
SELECT c.item_id, c.text FROM item_criteria c JOIN work_items w ON w.id = c.item_id
WHERE w.parent_id = @epic AND c.list = 'acceptance' ORDER BY c.item_id, c.number;

-- name: ListPlanWaits :many
-- What the items of a plan wait for, also outside of it.
SELECT r.item_id, r.other_id, o.number FROM item_relations r JOIN work_items w ON w.id = r.item_id JOIN work_items o ON o.id = r.other_id
WHERE w.parent_id = @epic AND r.kind = 'blocked_by' ORDER BY r.item_id, length(o.number), o.number;

-- name: CreatePlanRound :one
INSERT INTO plan_rounds (run_id, epic_id, number, request, changed_parts, started_by, faults_before)
SELECT @run_id, @epic_id, 1 + coalesce(max(r.number), 0), @request, @changed_parts, @started_by, @faults_before
FROM plan_rounds r WHERE r.epic_id = @epic_id
RETURNING number;

-- name: GetPlanRound :one
SELECT * FROM plan_rounds WHERE run_id = $1;

-- name: ListPlanRounds :many
SELECT r.*, p.login FROM plan_rounds r JOIN people p ON p.id = r.started_by WHERE r.epic_id = $1 ORDER BY r.number;

-- name: ListChangesOfRounds :many
-- The whole history of each item that one of the runs changed.
SELECT h.id, h.item_id, w.number, w.title, h.field, h.before, h.after, a.kind, a.run_id
FROM backlog_history h JOIN actors a ON a.id = h.actor_id JOIN work_items w ON w.id = h.item_id
WHERE h.item_id IN (SELECT c.item_id FROM backlog_history c JOIN actors r ON r.id = c.actor_id WHERE r.run_id = ANY (@runs::uuid[]))
ORDER BY length(w.number), w.number, h.id;

-- name: GetLogin :one
SELECT login FROM people WHERE id = $1;
