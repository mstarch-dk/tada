-- People rework a plan of a planner until they approve it (TASK-29.12, ADR-0038).
-- Only additions, so that an older service still works. A plan that has no row in
-- plans, from before this migration or from an older worker after it, is read
-- from its texts the first time that somebody works with it (internal/backlog).

-- +goose Up

-- What only tada reads of a planned item: place, work, lines, covers. Being a
-- column here, every change of it is in the history.
ALTER TABLE work_items ADD COLUMN planned jsonb CHECK (jsonb_typeof(planned) = 'object' AND octet_length(planned::text) <= 65536);
COMMENT ON COLUMN work_items.planned IS 'Of an item in a plan: its place, type of work (ADR-0006), estimated lines, and the parts of the specification that it covers';

CREATE TABLE plans (
    epic_id          uuid PRIMARY KEY REFERENCES work_items ON DELETE CASCADE,
    specification_id uuid NOT NULL REFERENCES work_items ON DELETE CASCADE,
    -- The text that the numbers of the parts and the faults are about.
    specification    text NOT NULL CHECK (char_length(specification) <= 65536),
    not_covered      jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(not_covered) = 'array'),
    -- What was wrong with it when the agent sent it, and cannot be found again.
    noted            jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(noted) = 'array'),
    -- As tada wrote both last, to tell its words from those that people added.
    faults           jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(faults) = 'array'),
    head             text NOT NULL DEFAULT '' CHECK (char_length(head) <= 65536),
    -- From here on, no agent changes the plan.
    approved_at      timestamptz,
    approved_by      uuid REFERENCES people,
    CONSTRAINT plan_approval_is_complete CHECK (num_nonnulls(approved_at, approved_by) IN (0, 2))
);
CREATE INDEX ON plans (specification_id);
COMMENT ON TABLE plans IS 'The plan that an agent made of a specification: an epic, what is wrong with it, and the approval of a person';

-- run_id is only a name: the run is deleted before the history of the plan.
CREATE TABLE plan_rounds (
    run_id         uuid PRIMARY KEY,
    epic_id        uuid NOT NULL REFERENCES plans ON DELETE CASCADE,
    number         integer NOT NULL CHECK (number > 0),
    request        text NOT NULL CHECK (char_length(request) <= 65536),
    -- What is new in the specification, in words of tada. Empty: nothing.
    changed_parts  text NOT NULL DEFAULT '' CHECK (char_length(changed_parts) <= 65536),
    started_by     uuid NOT NULL REFERENCES people,
    started_at     timestamptz NOT NULL DEFAULT now(),
    faults_before  integer NOT NULL,
    faults_after   integer,
    outcome        text CHECK (outcome IN ('succeeded', 'failed', 'stopped')),
    outcome_reason text,
    ended_at       timestamptz,
    UNIQUE (epic_id, number),
    CONSTRAINT round_has_reason CHECK (request <> '' OR changed_parts <> ''),
    CONSTRAINT round_end_is_complete CHECK (num_nonnulls(outcome, ended_at, faults_after) IN (0, 3))
);
COMMENT ON TABLE plan_rounds IS 'Each time that a person sent an agent to change a plan: the request, and how the run ended. What it changed is in the history';

-- +goose StatementBegin
-- Whoever ends a run: the worker, a person who stops it, or a limit.
CREATE FUNCTION end_plan_round() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    UPDATE plan_rounds r SET outcome = NEW.status, outcome_reason = NEW.end_reason, ended_at = NEW.ended_at,
        faults_after = (SELECT jsonb_array_length(p.faults) FROM plans p WHERE p.epic_id = r.epic_id)
    WHERE r.run_id = NEW.id AND r.ended_at IS NULL;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER end_plan_round AFTER UPDATE OF ended_at ON runs
    FOR EACH ROW WHEN (NEW.ended_at IS NOT NULL) EXECUTE FUNCTION end_plan_round();

-- An agent can now change a text after a person approved it, and one that a person
-- wrote. So the approval has to be later than the last text of an agent.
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

-- How long the arguments of a call may be is a setting of mcp-gateway now, which
-- Postgres does not know. It refuses a longer call before it stores anything.
ALTER TABLE tool_calls DROP CONSTRAINT tool_calls_arguments_check;

-- +goose Down
-- For new rows only: longer ones can be there.
ALTER TABLE tool_calls ADD CONSTRAINT tool_calls_arguments_check CHECK (octet_length(arguments::text) <= 65536) NOT VALID;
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
DROP TRIGGER end_plan_round ON runs;
DROP FUNCTION end_plan_round();
DROP TABLE plan_rounds, plans;
ALTER TABLE work_items DROP COLUMN planned;
