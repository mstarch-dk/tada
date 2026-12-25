-- The permission of a repository to work without an approval in tada, and the
-- items that may become public (ADR-0040). Nothing uses the permission yet: until
-- TASK-30.2 is done, every change still needs an approval.

-- +goose Up
-- What integrations saw on GitHub, also for repositories without a permission, so
-- that the owner can read what is missing. api has no credential for GitHub.
CREATE TABLE product_looks (
    repository_id    uuid PRIMARY KEY REFERENCES repositories,
    looked_at        timestamptz,                    -- the last look that saw everything; NULL: none yet
    private          boolean NOT NULL DEFAULT false, -- not everybody may read the product
    rules_changed_at timestamptz,                    -- the last change of a ruleset that tada needs
    obstacles        text[] NOT NULL DEFAULT '{}',   -- what forbids unattended work, in words for a person
    failure          text CHECK (char_length(failure) BETWEEN 1 AND 2000), -- of a look since then
    failed_at        timestamptz,
    CONSTRAINT failure_has_time CHECK ((failure IS NULL) = (failed_at IS NULL))
);
COMMENT ON TABLE product_looks IS 'Whether a repository on GitHub meets the conditions for unattended work, as integrations saw it last';

-- One row: the owner allows it. Without a row, every item is manual. The events
-- have the history.
CREATE TABLE unattended_permissions (
    repository_id uuid PRIMARY KEY REFERENCES repositories,
    allowed_at    timestamptz NOT NULL DEFAULT now(),
    allowed_by    uuid NOT NULL REFERENCES people,
    reason        text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 2000),
    private       boolean NOT NULL -- the product was private then, so agents could read every item
);
COMMENT ON TABLE unattended_permissions IS 'The repositories in which the owner allows work without an approval in tada (ADR-0040)';

ALTER TABLE work_items ADD COLUMN public boolean NOT NULL DEFAULT false;
COMMENT ON COLUMN work_items.public IS 'A person said that everybody may read what is in the item';

-- It depends on the permission and not on whether its conditions hold now. A run
-- could otherwise read everything while they do not, and show it when they do.
CREATE VIEW only_public_items AS
SELECT p.repository_id FROM unattended_permissions p LEFT JOIN product_looks l ON l.repository_id = p.repository_id
WHERE NOT (p.private AND coalesce(l.private, false));
COMMENT ON VIEW only_public_items IS 'The repositories whose agents get only items that are marked as public';
REVOKE INSERT, UPDATE, DELETE ON only_public_items FROM tada_service;

CREATE OR REPLACE VIEW agent_items AS
SELECT w.id, w.repository_id, w.number, w.type, w.state, w.title, w.body, w.labels, w.parent_id, w.updated_at,
       -- What an agent wrote is a kind of memory (T25). An addition by somebody
       -- else does not approve the rest.
       CASE WHEN by_agent.notes THEN '' ELSE w.notes END::text AS notes,
       concat_ws(E'\n\n', CASE WHEN by_agent.final_summary OR w.final_summary = '' THEN NULL ELSE w.final_summary END, approved_notes.text)::text AS final_summary,
       -- The parent of an item is seldom released: the work is in its children.
       (may_read.is AND approved.is AND w.state NOT IN ('draft', 'needs_info', 'declined'))::boolean AS decided,
       (may_read.is AND approved.is AND (w.released_at IS NOT NULL OR w.state = 'done'))::boolean AS readable
FROM work_items w
-- What an agent reads can be in its change, which everybody sees (T26).
CROSS JOIN LATERAL (SELECT w.public OR w.repository_id NOT IN (SELECT repository_id FROM only_public_items) AS is) may_read
CROSS JOIN LATERAL (SELECT
    coalesce(bool_or(h.field = 'notes' OR h.field = 'created' AND h.after ->> 'notes' <> ''), false) AS notes,
    coalesce(bool_or(h.field = 'final_summary' OR h.field = 'created' AND h.after ->> 'final_summary' <> ''), false) AS final_summary,
    max(h.id) FILTER (WHERE a.kind = 'run' AND (h.field IN ('created', 'title', 'body') OR h.field LIKE 'acceptance.%')) AS last_text
    FROM backlog_history h JOIN actors a ON a.id = h.actor_id
    WHERE h.item_id = w.id AND a.kind IN ('run', 'tada')) by_agent
-- The text of an agent counts after a person let it go on. An assistant can
-- change the state too, and that is not enough.
CROSS JOIN LATERAL (SELECT by_agent.last_text IS NULL OR EXISTS (
    SELECT FROM backlog_history h JOIN actors a ON a.id = h.actor_id
    WHERE h.item_id = w.id AND a.kind = 'person' AND h.id > by_agent.last_text
      AND (h.field = 'state' AND h.after #>> '{}' IN ('ready', 'in_progress', 'done') OR h.field = 'released_at' AND h.after IS NOT NULL)) AS is) approved
-- Only the text that a person approved. If it changed since, it is hidden.
CROSS JOIN LATERAL (SELECT string_agg(
    'Done: ' || n.done || E'\n\nDecided, and why: ' || n.decided || E'\n\nNot checked: ' || n.not_checked, E'\n\n' ORDER BY n.written_at, n.step_id) AS text
    FROM run_notes n WHERE n.item_id = w.id AND n.approved_sha256 = note_sha256(n.done, n.decided, n.not_checked)) approved_notes;

CREATE OR REPLACE VIEW item_readiness AS
SELECT w.id AS item_id, w.repository_id, own.blockers::integer AS open_blockers, own.requests::integer AS open_requests, own.children::integer AS children,
       w.state NOT IN ('done', 'declined') AND own.blockers + own.requests > 0 AS blocked,
       w.state = 'ready' AND own.blockers + own.requests = 0 AS ready,
       -- What tada may begin, as far as the item itself decides: pauses and
       -- limits come on top. The work of an epic is in its children.
       w.state = 'ready' AND own.blockers + own.requests = 0 AND w.released_at IS NOT NULL AND NOT w.for_person AND own.children = 0
       AND (w.public OR w.repository_id NOT IN (SELECT repository_id FROM only_public_items)) AS startable
FROM work_items w
CROSS JOIN LATERAL (SELECT
    (SELECT count(*) FROM item_relations r JOIN work_items b ON b.id = r.other_id WHERE r.item_id = w.id AND r.kind = 'blocked_by' AND b.state <> 'done') AS blockers,
    (SELECT count(*) FROM item_waits i JOIN requests q ON q.id = i.request_id WHERE i.item_id = w.id AND q.answer IS DISTINCT FROM 'yes') AS requests,
    (SELECT count(*) FROM work_items c WHERE c.parent_id = w.id) AS children) own;

-- +goose Down
CREATE OR REPLACE VIEW agent_items AS
SELECT w.id, w.repository_id, w.number, w.type, w.state, w.title, w.body, w.labels, w.parent_id, w.updated_at,
       -- What an agent wrote is a kind of memory (T25). An addition by somebody
       -- else does not approve the rest.
       CASE WHEN by_agent.notes THEN '' ELSE w.notes END::text AS notes,
       concat_ws(E'\n\n', CASE WHEN by_agent.final_summary OR w.final_summary = '' THEN NULL ELSE w.final_summary END, approved_notes.text)::text AS final_summary,
       -- The parent of an item is seldom released: the work is in its children.
       (approved.is AND w.state NOT IN ('draft', 'needs_info', 'declined'))::boolean AS decided,
       (approved.is AND (w.released_at IS NOT NULL OR w.state = 'done'))::boolean AS readable
FROM work_items w
CROSS JOIN LATERAL (SELECT
    coalesce(bool_or(h.field = 'notes' OR h.field = 'created' AND h.after ->> 'notes' <> ''), false) AS notes,
    coalesce(bool_or(h.field = 'final_summary' OR h.field = 'created' AND h.after ->> 'final_summary' <> ''), false) AS final_summary,
    max(h.id) FILTER (WHERE a.kind = 'run' AND (h.field IN ('created', 'title', 'body') OR h.field LIKE 'acceptance.%')) AS last_text
    FROM backlog_history h JOIN actors a ON a.id = h.actor_id
    WHERE h.item_id = w.id AND a.kind IN ('run', 'tada')) by_agent
-- The text of an agent counts after a person let it go on. An assistant can
-- change the state too, and that is not enough.
CROSS JOIN LATERAL (SELECT by_agent.last_text IS NULL OR EXISTS (
    SELECT FROM backlog_history h JOIN actors a ON a.id = h.actor_id
    WHERE h.item_id = w.id AND a.kind = 'person' AND h.id > by_agent.last_text
      AND (h.field = 'state' AND h.after #>> '{}' IN ('ready', 'in_progress', 'done') OR h.field = 'released_at' AND h.after IS NOT NULL)) AS is) approved
-- Only the text that a person approved. If it changed since, it is hidden.
CROSS JOIN LATERAL (SELECT string_agg(
    'Done: ' || n.done || E'\n\nDecided, and why: ' || n.decided || E'\n\nNot checked: ' || n.not_checked, E'\n\n' ORDER BY n.written_at, n.step_id) AS text
    FROM run_notes n WHERE n.item_id = w.id AND n.approved_sha256 = note_sha256(n.done, n.decided, n.not_checked)) approved_notes;

CREATE OR REPLACE VIEW item_readiness AS
SELECT w.id AS item_id, w.repository_id, own.blockers::integer AS open_blockers, own.requests::integer AS open_requests, own.children::integer AS children,
       w.state NOT IN ('done', 'declined') AND own.blockers + own.requests > 0 AS blocked,
       w.state = 'ready' AND own.blockers + own.requests = 0 AS ready,
       -- What tada may begin, as far as the item itself decides: pauses and
       -- limits come on top. The work of an epic is in its children.
       w.state = 'ready' AND own.blockers + own.requests = 0 AND w.released_at IS NOT NULL AND NOT w.for_person AND own.children = 0 AS startable
FROM work_items w
CROSS JOIN LATERAL (SELECT
    (SELECT count(*) FROM item_relations r JOIN work_items b ON b.id = r.other_id WHERE r.item_id = w.id AND r.kind = 'blocked_by' AND b.state <> 'done') AS blockers,
    (SELECT count(*) FROM item_waits i JOIN requests q ON q.id = i.request_id WHERE i.item_id = w.id AND q.answer IS DISTINCT FROM 'yes') AS requests,
    (SELECT count(*) FROM work_items c WHERE c.parent_id = w.id) AS children) own;
DROP VIEW only_public_items;
ALTER TABLE work_items DROP COLUMN public;
DROP TABLE unattended_permissions, product_looks;
