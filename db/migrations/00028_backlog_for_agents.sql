-- What agents read of the backlog (TASK-29.7, ADR-0038).

-- +goose Up

-- What the agents of a run get from the backlog at the start of each step, next
-- to the title and the body: copied when a person starts the run, so that later
-- edits do not change it either.
ALTER TABLE runs ADD COLUMN backlog text NOT NULL DEFAULT '' CHECK (char_length(backlog) <= 262144);

-- Agents read items only through this view, also when they search. So what is
-- not here cannot be found either.
CREATE VIEW agent_items AS
SELECT w.id, w.repository_id, w.number, w.type, w.state, w.title, w.body, w.labels, w.parent_id, w.updated_at,
       -- What an agent wrote is a kind of memory (T25): nobody has approved it,
       -- and the approval of a note does not exist yet (TASK-29.8). An addition
       -- by somebody else does not approve the rest.
       CASE WHEN by_agent.notes THEN '' ELSE w.notes END::text AS notes,
       CASE WHEN by_agent.final_summary THEN '' ELSE w.final_summary END::text AS final_summary,
       -- The parent of an item is seldom released: the work is in its children.
       (approved.is AND w.state NOT IN ('draft', 'needs_info', 'declined'))::boolean AS decided,
       (approved.is AND (w.released_at IS NOT NULL OR w.state = 'done'))::boolean AS readable
FROM work_items w
CROSS JOIN LATERAL (SELECT
    coalesce(bool_or(h.field = 'notes' OR h.field = 'created' AND h.after ->> 'notes' <> ''), false) AS notes,
    coalesce(bool_or(h.field = 'final_summary' OR h.field = 'created' AND h.after ->> 'final_summary' <> ''), false) AS final_summary,
    coalesce(bool_or(h.field = 'created' AND a.kind = 'run'), false) AS whole
    FROM backlog_history h JOIN actors a ON a.id = h.actor_id
    WHERE h.item_id = w.id AND a.kind IN ('run', 'tada')) by_agent
-- The text of a draft that a run proposed counts after a person let it go on.
-- An assistant can change the state too, and that is not enough.
CROSS JOIN LATERAL (SELECT NOT by_agent.whole OR EXISTS (
    SELECT FROM backlog_history h JOIN actors a ON a.id = h.actor_id
    WHERE h.item_id = w.id AND a.kind = 'person'
      AND (h.field = 'state' AND h.after #>> '{}' IN ('ready', 'in_progress', 'done') OR h.field = 'released_at' AND h.after IS NOT NULL)) AS is) approved;
COMMENT ON VIEW agent_items IS 'The items as agents may see them. Only those that are readable can be searched and read';
REVOKE INSERT, UPDATE, DELETE ON agent_items FROM tada_service;

-- +goose Down
DROP VIEW agent_items;
ALTER TABLE runs DROP COLUMN backlog;
