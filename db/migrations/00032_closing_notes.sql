-- Closing notes of agents, and their approval (TASK-29.8, ADR-0038). Only
-- additions, so that an older service still works.

-- +goose Up

-- run_id and step_id are only names: an approved note stays with its item when
-- the run is deleted (ADR-0027).
CREATE TABLE run_notes (
    step_id         uuid PRIMARY KEY,
    run_id          uuid NOT NULL,
    item_id         uuid NOT NULL REFERENCES work_items ON DELETE CASCADE,
    done            text NOT NULL CHECK (char_length(done) BETWEEN 1 AND 4000),
    decided         text NOT NULL CHECK (char_length(decided) BETWEEN 1 AND 4000),
    not_checked     text NOT NULL CHECK (char_length(not_checked) BETWEEN 1 AND 4000),
    written_at      timestamptz NOT NULL DEFAULT now(),
    -- Of the text that the approver saw, which can differ from the one here.
    approved_sha256 bytea,
    approved_by     uuid REFERENCES people,
    approved_at     timestamptz,
    CONSTRAINT approval_is_complete CHECK (num_nonnulls(approved_sha256, approved_by, approved_at) IN (0, 3))
);
CREATE INDEX ON run_notes (item_id);
CREATE INDEX ON run_notes (run_id);
COMMENT ON TABLE run_notes IS 'What an agent wrote at the end of its step: done, decided and why, not checked. Other agents read it only after a person approved exactly this text';

-- +goose StatementBegin
-- As JSON, so that no two notes with other texts give the same.
CREATE FUNCTION note_sha256(done text, decided text, not_checked text) RETURNS bytea
LANGUAGE sql IMMUTABLE SET search_path = pg_catalog, public, pg_temp AS $$
    SELECT sha256(convert_to(array_to_json(ARRAY[done, decided, not_checked])::text, 'UTF8'));
$$;

-- A change leaves staging when a person rejects it, takes the approval back or
-- closes its pull request. Whoever does it, the note goes out of sight too.
CREATE FUNCTION end_approval_of_note() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    UPDATE run_notes SET approved_sha256 = NULL, approved_by = NULL, approved_at = NULL WHERE run_id = NEW.id;
    RETURN NULL;
END
$$;

CREATE FUNCTION delete_unapproved_notes() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    DELETE FROM run_notes WHERE run_id = OLD.id AND approved_sha256 IS NULL;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER end_approval_of_note AFTER UPDATE OF withdrawn_at ON runs
    FOR EACH ROW WHEN (NEW.withdrawn_at IS NOT NULL) EXECUTE FUNCTION end_approval_of_note();
CREATE TRIGGER delete_unapproved_notes AFTER DELETE ON runs FOR EACH ROW EXECUTE FUNCTION delete_unapproved_notes();

-- As in 00028, with the approved notes behind the summary of the item.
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
    coalesce(bool_or(h.field = 'created' AND a.kind = 'run'), false) AS whole
    FROM backlog_history h JOIN actors a ON a.id = h.actor_id
    WHERE h.item_id = w.id AND a.kind IN ('run', 'tada')) by_agent
-- The text of a draft that a run proposed counts after a person let it go on.
-- An assistant can change the state too, and that is not enough.
CROSS JOIN LATERAL (SELECT NOT by_agent.whole OR EXISTS (
    SELECT FROM backlog_history h JOIN actors a ON a.id = h.actor_id
    WHERE h.item_id = w.id AND a.kind = 'person'
      AND (h.field = 'state' AND h.after #>> '{}' IN ('ready', 'in_progress', 'done') OR h.field = 'released_at' AND h.after IS NOT NULL)) AS is) approved
-- Only the text that a person approved. If it changed since, it is hidden.
CROSS JOIN LATERAL (SELECT string_agg(
    'Done: ' || n.done || E'\n\nDecided, and why: ' || n.decided || E'\n\nNot checked: ' || n.not_checked, E'\n\n' ORDER BY n.written_at, n.step_id) AS text
    FROM run_notes n WHERE n.item_id = w.id AND n.approved_sha256 = note_sha256(n.done, n.decided, n.not_checked)) approved_notes;

-- +goose Down
CREATE OR REPLACE VIEW agent_items AS
SELECT w.id, w.repository_id, w.number, w.type, w.state, w.title, w.body, w.labels, w.parent_id, w.updated_at,
       CASE WHEN by_agent.notes THEN '' ELSE w.notes END::text AS notes,
       CASE WHEN by_agent.final_summary THEN '' ELSE w.final_summary END::text AS final_summary,
       (approved.is AND w.state NOT IN ('draft', 'needs_info', 'declined'))::boolean AS decided,
       (approved.is AND (w.released_at IS NOT NULL OR w.state = 'done'))::boolean AS readable
FROM work_items w
CROSS JOIN LATERAL (SELECT
    coalesce(bool_or(h.field = 'notes' OR h.field = 'created' AND h.after ->> 'notes' <> ''), false) AS notes,
    coalesce(bool_or(h.field = 'final_summary' OR h.field = 'created' AND h.after ->> 'final_summary' <> ''), false) AS final_summary,
    coalesce(bool_or(h.field = 'created' AND a.kind = 'run'), false) AS whole
    FROM backlog_history h JOIN actors a ON a.id = h.actor_id
    WHERE h.item_id = w.id AND a.kind IN ('run', 'tada')) by_agent
CROSS JOIN LATERAL (SELECT NOT by_agent.whole OR EXISTS (
    SELECT FROM backlog_history h JOIN actors a ON a.id = h.actor_id
    WHERE h.item_id = w.id AND a.kind = 'person'
      AND (h.field = 'state' AND h.after #>> '{}' IN ('ready', 'in_progress', 'done') OR h.field = 'released_at' AND h.after IS NOT NULL)) AS is) approved;
DROP TRIGGER end_approval_of_note ON runs;
DROP TRIGGER delete_unapproved_notes ON runs;
DROP TABLE run_notes;
DROP FUNCTION note_sha256(text, text, text), end_approval_of_note(), delete_unapproved_notes();
