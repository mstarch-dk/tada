-- The merge passes the closing note of a change on (TASK-56.1, ADR-0038): other
-- agents get the text that the pull request showed. Only additions, so that an
-- older service still works.

-- +goose Up
ALTER TABLE run_notes
    ADD COLUMN shown        text[] CONSTRAINT shown_has_every_part CHECK (cardinality(shown) = 3 AND array_position(shown, NULL) IS NULL),
    ADD COLUMN passed_on_at timestamptz,
    ADD COLUMN reverted     boolean NOT NULL DEFAULT false,
    ADD COLUMN hidden_at    timestamptz,
    ADD COLUMN hidden_by    uuid REFERENCES people,
    ADD CONSTRAINT passed_on_as_shown CHECK (passed_on_at IS NULL OR shown IS NOT NULL),
    ADD CONSTRAINT hidden_by_somebody CHECK ((hidden_at IS NULL) = (hidden_by IS NULL));
COMMENT ON COLUMN run_notes.shown IS 'Done, decided and not checked, as the pull request showed them. NULL: it did not show the note';
COMMENT ON COLUMN run_notes.passed_on_at IS 'When tada saw that a person had merged the pull request that showed it';
COMMENT ON COLUMN run_notes.reverted IS 'The merged change was reverted, so agents do not get the note';
COMMENT ON TABLE run_notes IS 'What an agent wrote at the end of its step: done, decided and why, not checked. Other agents read it after a person approved exactly this text or merged a pull request that showed it';

UPDATE run_notes n SET reverted = true
FROM promotions p JOIN outcome_metrics m ON m.promotion_id = p.id WHERE p.run_id = n.run_id AND m.reverted_at IS NOT NULL;

-- Every note that a person has let go on, with the text that they could see.
-- readable: agents get it.
CREATE VIEW passed_notes AS
SELECT n.step_id, n.run_id, n.item_id, n.written_at, approved.is AS approved,
       CASE WHEN approved.is THEN n.done ELSE n.shown[1] END AS done,
       CASE WHEN approved.is THEN n.decided ELSE n.shown[2] END AS decided,
       CASE WHEN approved.is THEN n.not_checked ELSE n.shown[3] END AS not_checked,
       CASE WHEN approved.is THEN n.approved_by END AS approved_by,
       CASE WHEN approved.is THEN n.approved_at ELSE n.passed_on_at END AS passed_at,
       n.reverted, n.hidden_at, n.hidden_by, unmarked.is AS unmarked,
       n.hidden_at IS NULL AND NOT n.reverted AND NOT unmarked.is AS readable
FROM run_notes n
JOIN work_items w ON w.id = n.item_id
-- Only the text that a person approved. If it changed since, it is hidden.
CROSS JOIN LATERAL (SELECT coalesce(n.approved_sha256 = note_sha256(n.done, n.decided, n.not_checked), false) AS is) approved
-- What an agent reads can be in its change, which everybody sees (T26).
CROSS JOIN LATERAL (SELECT NOT w.public AND EXISTS (
    SELECT FROM product_looks l WHERE l.repository_id = w.repository_id AND l.looked_at IS NOT NULL AND NOT l.private) AS is) unmarked
WHERE approved.is OR n.passed_on_at IS NOT NULL;
COMMENT ON VIEW passed_notes IS 'The closing notes that an approval or a merge passed on, and whether agents get them';

-- As in 00041, with the notes of passed_notes, each marked as a claim.
CREATE OR REPLACE VIEW agent_items AS
SELECT w.id, w.repository_id, w.number, w.type, w.state, w.title, w.body, w.labels, w.parent_id, w.updated_at,
       -- What an agent wrote is a kind of memory (T25). An addition by somebody
       -- else does not approve the rest.
       CASE WHEN by_agent.notes THEN '' ELSE w.notes END::text AS notes,
       concat_ws(E'\n\n', CASE WHEN by_agent.final_summary OR w.final_summary = '' THEN NULL ELSE w.final_summary END, closing.text)::text AS final_summary,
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
CROSS JOIN LATERAL (SELECT string_agg(
    E'[tada: the agent of an earlier run wrote this closing note. Nobody has checked what it claims.]\n\nDone: '
    || n.done || E'\n\nDecided, and why: ' || n.decided || E'\n\nNot checked: ' || n.not_checked, E'\n\n' ORDER BY n.written_at, n.step_id) AS text
    FROM passed_notes n WHERE n.item_id = w.id AND n.readable) closing;

-- +goose StatementBegin
-- integrations sees a revert, and one that was undone. The notes of all runs of the
-- pull request follow it. It is kept here because the note outlives its run.
CREATE FUNCTION note_follows_revert() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    UPDATE run_notes SET reverted = NEW.reverted_at IS NOT NULL
    WHERE run_id IN (SELECT o.run_id FROM promotions p JOIN promotions o ON o.repository_id = p.repository_id AND o.pull_request_number = p.pull_request_number
                     WHERE p.id = NEW.promotion_id AND o.status IN ('merged', 'replaced'));
    RETURN NULL;
END
$$;

-- What agents do not get goes with its run.
CREATE OR REPLACE FUNCTION delete_unapproved_notes() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    DELETE FROM run_notes WHERE run_id = OLD.id AND (approved_sha256 IS NULL AND passed_on_at IS NULL OR reverted OR hidden_at IS NOT NULL);
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER note_follows_revert AFTER UPDATE OF reverted_at ON outcome_metrics
    FOR EACH ROW WHEN ((OLD.reverted_at IS NULL) <> (NEW.reverted_at IS NULL)) EXECUTE FUNCTION note_follows_revert();

GRANT SELECT ON passed_notes TO tada_api;
GRANT UPDATE (hidden_at, hidden_by) ON run_notes TO tada_api;
GRANT UPDATE (shown, passed_on_at, reverted) ON run_notes TO tada_integrations;

-- +goose Down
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

DROP TRIGGER note_follows_revert ON outcome_metrics;
DROP FUNCTION note_follows_revert();
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION delete_unapproved_notes() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    DELETE FROM run_notes WHERE run_id = OLD.id AND approved_sha256 IS NULL;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
DROP VIEW passed_notes;
ALTER TABLE run_notes DROP COLUMN shown, DROP COLUMN passed_on_at, DROP COLUMN reverted, DROP COLUMN hidden_at, DROP COLUMN hidden_by;
COMMENT ON TABLE run_notes IS 'What an agent wrote at the end of its step: done, decided and why, not checked. Other agents read it only after a person approved exactly this text';
