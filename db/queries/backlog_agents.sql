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
