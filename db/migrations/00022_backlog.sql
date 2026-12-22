-- The shared backlog (TASK-29.1, ADR-0038). What must hold whoever writes is
-- here: also the services that lead runs change the state of an item. Who may do
-- what, and everything else, is in internal/backlog.
--
-- Whoever changes something says who they are with act_as(…), for the rest of
-- the transaction. Without it, the history names tada itself.

-- +goose Up

-- Who did something. Several tables and the history point here, because "a
-- person" is not enough: an assistant acts for one, and an import has names that
-- tada does not know.
CREATE TABLE actors (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    kind       text NOT NULL CHECK (kind IN ('person', 'assistant', 'run', 'tada', 'imported')),
    person_id  uuid REFERENCES people, -- of an assistant: for whom it acts
    run_id     uuid,                   -- only a name: the run is deleted before what it wrote
    -- Of an assistant: that of its token. Of an import: as it was, or NULL if nobody was named.
    name       text CHECK (char_length(name) BETWEEN 1 AND 200),
    UNIQUE NULLS NOT DISTINCT (kind, person_id, run_id, name),
    CONSTRAINT actor_is_named CHECK (
        (kind IN ('person', 'assistant')) = (person_id IS NOT NULL) AND (kind = 'run') = (run_id IS NOT NULL)
        AND (kind IN ('assistant', 'imported') OR name IS NULL) AND (kind <> 'assistant' OR name IS NOT NULL))
);
CREATE INDEX ON actors (person_id);
COMMENT ON TABLE actors IS 'Who did something in the backlog: a person, the assistant of one, a run, tada, or a name from an import';
REVOKE UPDATE, DELETE ON actors FROM tada_service;

-- +goose StatementBegin
CREATE FUNCTION actor_id(a_kind text, a_person uuid, a_run uuid, a_name text) RETURNS uuid
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    found_id uuid;
BEGIN
    LOOP
        SELECT id INTO found_id FROM actors
        WHERE kind = a_kind AND person_id IS NOT DISTINCT FROM a_person AND run_id IS NOT DISTINCT FROM a_run AND name IS NOT DISTINCT FROM a_name;
        EXIT WHEN found_id IS NOT NULL;
        INSERT INTO actors (kind, person_id, run_id, name) VALUES (a_kind, a_person, a_run, a_name) ON CONFLICT DO NOTHING;
    END LOOP;
    RETURN found_id;
END
$$;

CREATE FUNCTION act_as(a_kind text, a_person uuid, a_run uuid, a_name text) RETURNS uuid
LANGUAGE sql SET search_path = pg_catalog, public, pg_temp AS $$
    SELECT set_config('tada.actor', actor_id(a_kind, a_person, a_run, a_name)::text, true)::uuid;
$$;

CREATE FUNCTION current_actor() RETURNS uuid
LANGUAGE sql SET search_path = pg_catalog, public, pg_temp AS $$
    SELECT coalesce(nullif(current_setting('tada.actor', true), '')::uuid, actor_id('tada', NULL, NULL, NULL));
$$;
-- +goose StatementEnd

CREATE TABLE backlogs (
    repository_id uuid PRIMARY KEY REFERENCES repositories,
    -- Of new numbers. An imported item keeps its own.
    item_prefix   text NOT NULL CHECK (item_prefix ~ '^[A-Z][A-Z0-9]{0,15}$'),
    -- The definition of done that a new item begins with.
    done_defaults text[] NOT NULL DEFAULT '{}' CHECK (cardinality(done_defaults) <= 50 AND octet_length(done_defaults::text) <= 65536),
    version       integer NOT NULL DEFAULT 1
);
COMMENT ON TABLE backlogs IS 'The settings of the backlog of a repository. Whoever changes numbers or relations holds its row';

-- +goose StatementBegin
-- acme/market-radar gives MR, acme/tada gives TADA.
CREATE FUNCTION default_item_prefix(repository text) RETURNS text
LANGUAGE sql IMMUTABLE SET search_path = pg_catalog, public, pg_temp AS $$
    SELECT coalesce(nullif(ltrim(CASE WHEN cardinality(words) > 1
               THEN (SELECT string_agg(left(w, 1), '' ORDER BY n) FROM unnest(words[1:5]) WITH ORDINALITY u (w, n))
               ELSE left(words[1], 10) END, '0123456789'), ''), 'ITEM')
    FROM (SELECT array_remove(regexp_split_to_array(upper(regexp_replace(repository, '^.*/', '')), '[^A-Z0-9]+'), '') AS words) split;
$$;

CREATE FUNCTION add_backlog() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    INSERT INTO backlogs (repository_id, item_prefix) VALUES (NEW.id, default_item_prefix(NEW.product_name));
    RETURN NULL;
END
$$;
-- +goose StatementEnd
INSERT INTO backlogs (repository_id, item_prefix) SELECT id, default_item_prefix(product_name) FROM repositories;
CREATE TRIGGER add_backlog AFTER INSERT ON repositories FOR EACH ROW EXECUTE FUNCTION add_backlog();

-- Stays when the item is deleted, so that a number in a commit never means
-- another item later.
CREATE TABLE item_numbers (
    repository_id uuid NOT NULL REFERENCES repositories,
    number        text NOT NULL CHECK (number ~ '^[A-Z][A-Z0-9]*-[0-9]{1,9}([.][0-9]{1,9})*$' AND char_length(number) <= 60),
    PRIMARY KEY (repository_id, number)
);
COMMENT ON TABLE item_numbers IS 'Every number that an item has or had. None is used again';
REVOKE UPDATE, DELETE ON item_numbers FROM tada_service;

CREATE TABLE milestones (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    repository_id uuid NOT NULL REFERENCES repositories,
    key           text NOT NULL CHECK (key ~ '^m-[0-9]{1,9}$'),
    title         text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 500),
    body          text NOT NULL DEFAULT '' CHECK (char_length(body) <= 65536),
    due_date      date,
    archived_at   timestamptz,
    version       integer NOT NULL DEFAULT 1,
    UNIQUE (repository_id, key),
    UNIQUE (id, repository_id)
);
COMMENT ON TABLE milestones IS 'Items that belong to one goal';

ALTER TABLE work_items
    DROP CONSTRAINT work_items_type_check,
    ALTER COLUMN type DROP NOT NULL,
    ALTER COLUMN created_by DROP NOT NULL, -- a run can create a draft
    ADD COLUMN number         text,
    ADD COLUMN version        integer NOT NULL DEFAULT 1,
    ADD COLUMN parent_id      uuid,
    ADD COLUMN milestone_id   uuid,
    ADD COLUMN for_person     boolean NOT NULL DEFAULT false,
    ADD COLUMN labels         text[] NOT NULL DEFAULT '{}' CHECK (cardinality(labels) <= 50 AND octet_length(labels::text) <= 8192),
    ADD COLUMN priority       text CHECK (priority IN ('high', 'medium', 'low')),
    ADD COLUMN rank           double precision CHECK (rank >= 0 AND rank < 'Infinity'), -- the order by hand, the lowest first
    ADD COLUMN due_date       date,
    ADD COLUMN plan           text NOT NULL DEFAULT '' CHECK (char_length(plan) <= 262144),
    ADD COLUMN notes          text NOT NULL DEFAULT '' CHECK (char_length(notes) <= 262144),
    ADD COLUMN final_summary  text NOT NULL DEFAULT '' CHECK (char_length(final_summary) <= 262144),
    ADD COLUMN "references"   text[] NOT NULL DEFAULT '{}' CHECK (cardinality("references") <= 1000 AND octet_length("references"::text) <= 262144),
    ADD COLUMN documentation  text[] NOT NULL DEFAULT '{}' CHECK (cardinality(documentation) <= 1000 AND octet_length(documentation::text) <= 262144),
    ADD COLUMN decisions      text[] NOT NULL DEFAULT '{}' CHECK (cardinality(decisions) <= 1000 AND octet_length(decisions::text) <= 262144),
    ADD COLUMN changed_files  text[] NOT NULL DEFAULT '{}' CHECK (cardinality(changed_files) <= 1000 AND octet_length(changed_files::text) <= 262144),
    ADD COLUMN decline_reason text CHECK (char_length(decline_reason) BETWEEN 1 AND 2000),
    ADD COLUMN taken_by       uuid REFERENCES actors,
    ADD COLUMN taken_at       timestamptz,
    -- The release: a person's decision that tada may do this text.
    ADD COLUMN released_at    timestamptz,
    ADD COLUMN released_by    uuid REFERENCES people,
    ADD COLUMN release_type   text CHECK (release_type IN ('bug_fix')), -- the supported types of ADR-0006
    ADD COLUMN release_mode   text CHECK (release_mode IN ('auto', 'plan', 'manual')); -- ADR-0040

UPDATE work_items SET type = 'bug';
UPDATE work_items w SET number = b.item_prefix || '-' || n.n
FROM (SELECT id, row_number() OVER (PARTITION BY repository_id ORDER BY created_at, id) AS n FROM work_items) n, backlogs b
WHERE n.id = w.id AND b.repository_id = w.repository_id;
INSERT INTO item_numbers (repository_id, number) SELECT repository_id, number FROM work_items;
UPDATE work_items w SET taken_by = actor_id('tada', NULL, NULL, NULL), taken_at = w.updated_at WHERE state = 'in_progress';
UPDATE work_items SET decline_reason = 'declined before there was a reason' WHERE state = 'declined';

ALTER TABLE work_items
    ALTER COLUMN number SET NOT NULL,
    ADD CONSTRAINT work_items_type_check CHECK (type IN ('feature', 'bug', 'enhancement', 'task', 'chore', 'docs', 'spike')),
    ADD CONSTRAINT one_item_per_number UNIQUE (repository_id, number),
    ADD CONSTRAINT number_is_kept FOREIGN KEY (repository_id, number) REFERENCES item_numbers,
    ADD CONSTRAINT item_of_repository UNIQUE (id, repository_id),
    ADD CONSTRAINT parent_in_the_repository FOREIGN KEY (parent_id, repository_id) REFERENCES work_items (id, repository_id),
    ADD CONSTRAINT milestone_in_the_repository FOREIGN KEY (milestone_id, repository_id) REFERENCES milestones (id, repository_id),
    ADD CONSTRAINT taken_is_in_progress CHECK ((taken_by IS NULL) = (taken_at IS NULL) AND (taken_by IS NULL OR state = 'in_progress')),
    ADD CONSTRAINT declined_has_reason CHECK ((state = 'declined') = (decline_reason IS NOT NULL)),
    ADD CONSTRAINT release_is_complete CHECK (num_nonnulls(released_at, released_by, release_type, release_mode) IN (0, 4)),
    ADD CONSTRAINT released_can_begin CHECK (released_at IS NULL OR state IN ('ready', 'in_progress')),
    ADD CONSTRAINT not_released_for_a_person CHECK (released_at IS NULL OR NOT for_person);
CREATE INDEX ON work_items (parent_id);
CREATE INDEX ON work_items (milestone_id);
CREATE INDEX ON work_items USING gin (labels);
COMMENT ON TABLE work_items IS 'The backlog: what somebody asked for, its place in the plan, its state, and whether a person released it to tada';

CREATE TABLE item_relations (
    repository_id uuid NOT NULL REFERENCES repositories,
    item_id       uuid NOT NULL,
    kind          text NOT NULL CHECK (kind IN ('blocked_by', 'related', 'discovered_from')),
    other_id      uuid NOT NULL,
    PRIMARY KEY (item_id, kind, other_id),
    CONSTRAINT item_in_the_repository FOREIGN KEY (item_id, repository_id) REFERENCES work_items (id, repository_id) ON DELETE CASCADE,
    -- Without CASCADE: deleting an item must not free the ones that wait for it.
    CONSTRAINT other_in_the_repository FOREIGN KEY (other_id, repository_id) REFERENCES work_items (id, repository_id),
    CONSTRAINT not_to_itself CHECK (item_id <> other_id)
);
CREATE INDEX ON item_relations (other_id);
CREATE UNIQUE INDEX related_once ON item_relations (least(item_id, other_id), greatest(item_id, other_id)) WHERE kind = 'related';
COMMENT ON TABLE item_relations IS 'Links between items of one repository. The parent is in work_items';

CREATE TABLE item_assignees (
    item_id   uuid NOT NULL REFERENCES work_items ON DELETE CASCADE,
    person_id uuid REFERENCES people,
    name      text CHECK (char_length(name) BETWEEN 1 AND 200), -- somebody whom tada does not know
    CONSTRAINT one_assignee CHECK (num_nonnulls(person_id, name) = 1),
    CONSTRAINT assigned_once UNIQUE NULLS NOT DISTINCT (item_id, person_id, name)
);
CREATE INDEX ON item_assignees (person_id);
COMMENT ON TABLE item_assignees IS 'Who should do an item. Who does it now is in work_items';

CREATE TABLE item_criteria (
    item_id uuid NOT NULL REFERENCES work_items ON DELETE CASCADE,
    list    text NOT NULL CHECK (list IN ('acceptance', 'done')),
    number  integer NOT NULL CHECK (number > 0),
    text    text NOT NULL CHECK (char_length(text) BETWEEN 1 AND 4000),
    met     boolean NOT NULL DEFAULT false,
    PRIMARY KEY (item_id, list, number)
);
COMMENT ON TABLE item_criteria IS 'The acceptance criteria and the definition of done of an item, each open or met';

CREATE TABLE item_questions (
    item_id     uuid NOT NULL REFERENCES work_items ON DELETE CASCADE,
    number      integer NOT NULL CHECK (number > 0),
    text        text NOT NULL CHECK (char_length(text) BETWEEN 1 AND 65536),
    asked_by    uuid NOT NULL REFERENCES actors,
    asked_at    timestamptz NOT NULL DEFAULT now(),
    answer      text CHECK (char_length(answer) BETWEEN 1 AND 65536),
    answered_by uuid REFERENCES actors,
    answered_at timestamptz,
    PRIMARY KEY (item_id, number),
    CONSTRAINT answer_has_author CHECK (num_nonnulls(answer, answered_by, answered_at) IN (0, 3))
);
CREATE INDEX ON item_questions (item_id) WHERE answer IS NULL;
COMMENT ON TABLE item_questions IS 'Questions about an item, with their answers. A yes or no that something waits for is in requests';

CREATE TABLE item_comments (
    item_id    uuid NOT NULL REFERENCES work_items ON DELETE CASCADE,
    number     integer NOT NULL CHECK (number > 0),
    text       text NOT NULL CHECK (char_length(text) BETWEEN 1 AND 65536),
    author     uuid NOT NULL REFERENCES actors,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (item_id, number)
);
COMMENT ON TABLE item_comments IS 'Remarks on an item. Services can only add them';
REVOKE UPDATE, DELETE ON item_comments FROM tada_service;

CREATE TABLE requests (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    repository_id uuid NOT NULL REFERENCES repositories,
    number        integer NOT NULL CHECK (number > 0),
    question      text NOT NULL CHECK (char_length(question) BETWEEN 1 AND 4000),
    reason        text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 65536),
    -- What a yes covers. NULL: the whole repository.
    item_id       uuid,
    -- A yes widens what tada or an agent may do, so only an admin can give it.
    widens        boolean NOT NULL DEFAULT true,
    asked_by      uuid NOT NULL REFERENCES actors,
    asked_at      timestamptz NOT NULL DEFAULT now(),
    -- A withdrawn answer says who took it back, and can be given again. The
    -- history has the one before.
    answer        text CHECK (answer IN ('yes', 'no', 'withdrawn')),
    answered_by   uuid REFERENCES people,
    answered_at   timestamptz,
    answer_reason text CHECK (char_length(answer_reason) BETWEEN 1 AND 2000),
    version       integer NOT NULL DEFAULT 1,
    UNIQUE (repository_id, number),
    UNIQUE (id, repository_id),
    CONSTRAINT scope_in_the_repository FOREIGN KEY (item_id, repository_id) REFERENCES work_items (id, repository_id),
    CONSTRAINT answer_is_complete CHECK (num_nonnulls(answer, answered_by, answered_at, answer_reason) IN (0, 4))
);
CREATE INDEX ON requests (item_id);
CREATE UNIQUE INDEX asked_once ON requests (repository_id, item_id, md5(question)) NULLS NOT DISTINCT;
COMMENT ON TABLE requests IS 'A question to a person that a yes or a no answers, for one item or the repository, with the answer';

CREATE TABLE item_waits (
    repository_id uuid NOT NULL REFERENCES repositories,
    item_id       uuid NOT NULL,
    request_id    uuid NOT NULL,
    PRIMARY KEY (item_id, request_id),
    CONSTRAINT waiting_in_the_repository FOREIGN KEY (item_id, repository_id) REFERENCES work_items (id, repository_id) ON DELETE CASCADE,
    CONSTRAINT request_in_the_repository FOREIGN KEY (request_id, repository_id) REFERENCES requests (id, repository_id)
);
CREATE INDEX ON item_waits (request_id);
COMMENT ON TABLE item_waits IS 'Which items wait for the yes of which request';

CREATE TABLE backlog_history (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    repository_id uuid NOT NULL REFERENCES repositories,
    -- What was changed; none: the settings of the backlog. Checked at the end
    -- of the transaction, because deleting an item writes entries too.
    item_id       uuid REFERENCES work_items DEFERRABLE INITIALLY DEFERRED,
    request_id    uuid REFERENCES requests DEFERRABLE INITIALLY DEFERRED,
    milestone_id  uuid REFERENCES milestones DEFERRABLE INITIALLY DEFERRED,
    field         text NOT NULL, -- "created" has the whole row; "acceptance.2" is the second criterion
    before        jsonb,
    after         jsonb,
    actor_id      uuid NOT NULL REFERENCES actors,
    occurred_at   timestamptz NOT NULL DEFAULT now(),
    recorded_at   timestamptz NOT NULL DEFAULT now(),
    imported      boolean NOT NULL DEFAULT false,
    CONSTRAINT about_one_thing CHECK (num_nonnulls(item_id, request_id, milestone_id) <= 1),
    -- Only an import can say that something happened earlier, and it shows.
    CONSTRAINT only_imports_are_dated_back CHECK (occurred_at = recorded_at OR (imported AND occurred_at < recorded_at))
);
CREATE INDEX ON backlog_history (item_id, id);
CREATE INDEX ON backlog_history (request_id);
CREATE INDEX ON backlog_history (milestone_id);
CREATE INDEX ON backlog_history (actor_id);
COMMENT ON TABLE backlog_history IS 'Every change of a field in the backlog: who, when, before and after. Triggers write it, and services can only add to it';
REVOKE INSERT, UPDATE, DELETE ON backlog_history FROM tada_service;
GRANT INSERT (repository_id, item_id, request_id, milestone_id, field, before, after, actor_id, occurred_at, imported) ON backlog_history TO tada_service;

INSERT INTO backlog_history (repository_id, item_id, field, after, actor_id, occurred_at, imported)
SELECT repository_id, id, 'created', jsonb_build_object('number', number, 'title', title), actor_id('person', created_by, NULL, NULL), created_at, true
FROM work_items WHERE created_at < now();

-- +goose StatementBegin
CREATE FUNCTION prepare_item() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    prefix text;
BEGIN
    IF TG_OP = 'INSERT' THEN
        -- A service from before this migration writes that.
        IF NEW.type = 'bug_fix' THEN
            NEW.type := 'bug';
        END IF;
        SELECT item_prefix INTO prefix FROM backlogs WHERE repository_id = NEW.repository_id FOR NO KEY UPDATE;
        IF NEW.number IS NULL THEN
            SELECT prefix || '-' || 1 + coalesce(max(substring(number FROM '-([0-9]+)')::bigint), 0) INTO NEW.number
            FROM item_numbers WHERE repository_id = NEW.repository_id AND split_part(number, '-', 1) = prefix;
        END IF;
        INSERT INTO item_numbers (repository_id, number) VALUES (NEW.repository_id, NEW.number);
        RETURN NEW;
    END IF;

    IF (NEW.id, NEW.repository_id, NEW.number) IS DISTINCT FROM (OLD.id, OLD.repository_id, OLD.number) THEN
        RAISE EXCEPTION 'an item keeps its number and its repository' USING ERRCODE = 'check_violation', CONSTRAINT = 'item_keeps_its_number';
    END IF;
    NEW.version := OLD.version + 1;
    IF NEW.updated_at = OLD.updated_at THEN
        NEW.updated_at := now();
    END IF;
    IF NEW.state <> 'in_progress' THEN
        NEW.taken_by := NULL;
        NEW.taken_at := NULL;
    END IF;
    IF NEW.state <> 'declined' THEN
        NEW.decline_reason := NULL;
    END IF;
    -- Whatever comes back, such as a failed item, needs a new decision.
    IF NEW.state NOT IN ('ready', 'in_progress') THEN
        NEW.released_at := NULL;
        NEW.released_by := NULL;
        NEW.release_type := NULL;
        NEW.release_mode := NULL;
    END IF;
    RETURN NEW;
END
$$;

CREATE FUNCTION next_version() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    NEW.version := OLD.version + 1;
    RETURN NEW;
END
$$;

-- Two transactions that each add one half of a circle wait for each other at
-- the row of the backlog, so the second one sees the first.
CREATE FUNCTION refuse_circle_of_parents() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    PERFORM FROM backlogs WHERE repository_id = NEW.repository_id FOR NO KEY UPDATE;
    IF EXISTS (
        WITH RECURSIVE above AS (
            SELECT NEW.parent_id AS id
            UNION
            SELECT w.parent_id FROM above a JOIN work_items w ON w.id = a.id WHERE w.parent_id IS NOT NULL
        ) SELECT FROM above WHERE id = NEW.id) THEN
        RAISE EXCEPTION 'this would make a circle of parents' USING ERRCODE = 'check_violation', CONSTRAINT = 'no_circle_of_parents';
    END IF;
    RETURN NULL;
END
$$;

CREATE FUNCTION refuse_circle_of_relations() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    PERFORM FROM backlogs WHERE repository_id = NEW.repository_id FOR NO KEY UPDATE;
    IF EXISTS (
        WITH RECURSIVE reached AS (
            SELECT NEW.other_id AS id
            UNION
            SELECT r.other_id FROM reached a JOIN item_relations r ON r.item_id = a.id AND r.kind = NEW.kind
        ) SELECT FROM reached WHERE id = NEW.item_id) THEN
        RAISE EXCEPTION 'this would make a circle of items' USING ERRCODE = 'check_violation', CONSTRAINT = 'no_circle_of_relations';
    END IF;
    RETURN NULL;
END
$$;

-- A yes for one item covers no other.
CREATE FUNCTION check_scope_of_wait() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
BEGIN
    IF EXISTS (SELECT FROM requests WHERE id = NEW.request_id AND item_id <> NEW.item_id) THEN
        RAISE EXCEPTION 'the request is only for another item' USING ERRCODE = 'check_violation', CONSTRAINT = 'request_covers_the_item';
    END IF;
    RETURN NULL;
END
$$;

-- For items, requests, milestones and settings: one entry for each column that
-- changed.
CREATE FUNCTION log_backlog_row() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    old_row jsonb := '{}';
    new_row jsonb := to_jsonb(NEW);
    item uuid;
    request uuid;
    milestone uuid;
BEGIN
    CASE TG_TABLE_NAME
        WHEN 'work_items' THEN item := NEW.id;
        WHEN 'requests' THEN request := NEW.id;
        WHEN 'milestones' THEN milestone := NEW.id;
        ELSE NULL;
    END CASE;
    IF TG_OP = 'UPDATE' THEN
        old_row := to_jsonb(OLD);
    END IF;
    IF TG_TABLE_NAME = 'work_items' THEN
        -- Names instead of keys, which say nothing to a reader.
        new_row := new_row - 'parent_id' - 'milestone_id' - 'taken_by' || jsonb_build_object(
            'parent', (SELECT number FROM work_items WHERE id = NEW.parent_id),
            'milestone', (SELECT key FROM milestones WHERE id = NEW.milestone_id),
            'taken_by', (SELECT jsonb_strip_nulls(to_jsonb(a) - 'id') FROM actors a WHERE id = NEW.taken_by));
        IF TG_OP = 'UPDATE' THEN
            old_row := old_row - 'parent_id' - 'milestone_id' - 'taken_by' || jsonb_build_object(
                'parent', (SELECT number FROM work_items WHERE id = OLD.parent_id),
                'milestone', (SELECT key FROM milestones WHERE id = OLD.milestone_id),
                'taken_by', (SELECT jsonb_strip_nulls(to_jsonb(a) - 'id') FROM actors a WHERE id = OLD.taken_by));
        END IF;
    END IF;
    new_row := new_row - 'id' - 'repository_id' - 'version' - 'updated_at';
    IF TG_OP = 'INSERT' THEN
        INSERT INTO backlog_history (repository_id, item_id, request_id, milestone_id, field, after, actor_id)
        VALUES (NEW.repository_id, item, request, milestone, 'created', jsonb_strip_nulls(new_row), current_actor());
    ELSE
        INSERT INTO backlog_history (repository_id, item_id, request_id, milestone_id, field, before, after, actor_id)
        SELECT NEW.repository_id, item, request, milestone, n.key, nullif(old_row -> n.key, 'null'), nullif(n.value, 'null'), current_actor()
        FROM jsonb_each(new_row) n WHERE n.value IS DISTINCT FROM old_row -> n.key;
    END IF;
    RETURN NULL;
END
$$;

-- For the lists of an item: one entry for each row that changed.
CREATE FUNCTION log_item_part() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    old_row jsonb := CASE WHEN TG_OP <> 'INSERT' THEN to_jsonb(OLD) END;
    new_row jsonb := CASE WHEN TG_OP <> 'DELETE' THEN to_jsonb(NEW) END;
    one jsonb := coalesce(new_row, old_row);
    item uuid := (one ->> 'item_id')::uuid;
    repository uuid;
    name text;
BEGIN
    SELECT repository_id INTO repository FROM work_items WHERE id = item;
    IF repository IS NULL THEN -- the item itself is being deleted
        RETURN NULL;
    END IF;
    CASE TG_TABLE_NAME
        WHEN 'item_relations' THEN
            name := one ->> 'kind';
            old_row := (SELECT to_jsonb(number) FROM work_items WHERE id = (old_row ->> 'other_id')::uuid);
            new_row := (SELECT to_jsonb(number) FROM work_items WHERE id = (new_row ->> 'other_id')::uuid);
        WHEN 'item_waits' THEN
            name := 'waits_for';
            old_row := (SELECT to_jsonb(number) FROM requests WHERE id = (old_row ->> 'request_id')::uuid);
            new_row := (SELECT to_jsonb(number) FROM requests WHERE id = (new_row ->> 'request_id')::uuid);
        WHEN 'item_assignees' THEN name := 'assignee';
        WHEN 'item_criteria' THEN name := (one ->> 'list') || '.' || (one ->> 'number');
        WHEN 'item_questions' THEN name := 'question.' || (one ->> 'number');
        WHEN 'item_comments' THEN name := 'comment.' || (one ->> 'number');
    END CASE;
    IF jsonb_typeof(coalesce(new_row, old_row)) = 'object' THEN
        old_row := jsonb_strip_nulls(old_row - 'item_id' - 'number' - 'list');
        new_row := jsonb_strip_nulls(new_row - 'item_id' - 'number' - 'list');
    END IF;
    IF old_row IS DISTINCT FROM new_row THEN
        INSERT INTO backlog_history (repository_id, item_id, field, before, after, actor_id)
        VALUES (repository, item, name, old_row, new_row, current_actor());
    END IF;
    RETURN NULL;
END
$$;

-- The only way to delete an item, for an admin: internal/backlog checks the
-- role. The number stays used, and the audit log says who did it. Runs, and
-- items that point to this one, stop it.
CREATE FUNCTION delete_work_item(doomed uuid, by_person uuid, by_service text) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp AS $$
DECLARE
    own_requests uuid[] := ARRAY(SELECT id FROM requests WHERE item_id = doomed);
BEGIN
    INSERT INTO events (type, service, person_id, repository_id, work_item_id, data)
    SELECT 'work_item.deleted', by_service, by_person, repository_id, id, jsonb_build_object('number', number) FROM work_items WHERE id = doomed;
    DELETE FROM item_waits WHERE item_id = doomed;
    DELETE FROM requests WHERE id = ANY (own_requests);
    DELETE FROM work_items WHERE id = doomed;
    DELETE FROM backlog_history WHERE item_id = doomed OR request_id = ANY (own_requests);
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION delete_work_item(uuid, uuid, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION delete_work_item(uuid, uuid, text) TO tada_service;
REVOKE DELETE ON work_items, requests, milestones, backlogs FROM tada_service;

CREATE TRIGGER prepare_item BEFORE INSERT OR UPDATE ON work_items FOR EACH ROW EXECUTE FUNCTION prepare_item();
CREATE TRIGGER next_version BEFORE UPDATE ON requests FOR EACH ROW EXECUTE FUNCTION next_version();
CREATE TRIGGER next_version BEFORE UPDATE ON milestones FOR EACH ROW EXECUTE FUNCTION next_version();
CREATE TRIGGER next_version BEFORE UPDATE ON backlogs FOR EACH ROW EXECUTE FUNCTION next_version();
CREATE TRIGGER refuse_circle AFTER INSERT OR UPDATE OF parent_id ON work_items FOR EACH ROW WHEN (NEW.parent_id IS NOT NULL) EXECUTE FUNCTION refuse_circle_of_parents();
CREATE TRIGGER refuse_circle AFTER INSERT OR UPDATE ON item_relations FOR EACH ROW WHEN (NEW.kind <> 'related') EXECUTE FUNCTION refuse_circle_of_relations();
CREATE TRIGGER check_scope AFTER INSERT OR UPDATE ON item_waits FOR EACH ROW EXECUTE FUNCTION check_scope_of_wait();
CREATE TRIGGER log_change AFTER INSERT OR UPDATE ON work_items FOR EACH ROW EXECUTE FUNCTION log_backlog_row();
CREATE TRIGGER log_change AFTER INSERT OR UPDATE ON requests FOR EACH ROW EXECUTE FUNCTION log_backlog_row();
CREATE TRIGGER log_change AFTER INSERT OR UPDATE ON milestones FOR EACH ROW EXECUTE FUNCTION log_backlog_row();
CREATE TRIGGER log_change AFTER UPDATE ON backlogs FOR EACH ROW EXECUTE FUNCTION log_backlog_row();
CREATE TRIGGER log_change AFTER INSERT OR UPDATE OR DELETE ON item_relations FOR EACH ROW EXECUTE FUNCTION log_item_part();
CREATE TRIGGER log_change AFTER INSERT OR UPDATE OR DELETE ON item_waits FOR EACH ROW EXECUTE FUNCTION log_item_part();
CREATE TRIGGER log_change AFTER INSERT OR UPDATE OR DELETE ON item_assignees FOR EACH ROW EXECUTE FUNCTION log_item_part();
CREATE TRIGGER log_change AFTER INSERT OR UPDATE OR DELETE ON item_criteria FOR EACH ROW EXECUTE FUNCTION log_item_part();
CREATE TRIGGER log_change AFTER INSERT OR UPDATE OR DELETE ON item_questions FOR EACH ROW EXECUTE FUNCTION log_item_part();
CREATE TRIGGER log_change AFTER INSERT ON item_comments FOR EACH ROW EXECUTE FUNCTION log_item_part();

-- What follows from the relations. Only done frees what waits: a declined
-- blocker needs a person who removes it.
CREATE VIEW item_readiness AS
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
REVOKE INSERT, UPDATE, DELETE ON item_readiness FROM tada_service;

-- +goose Down
DROP VIEW item_readiness;
DROP TRIGGER prepare_item ON work_items;
DROP TRIGGER refuse_circle ON work_items;
DROP TRIGGER log_change ON work_items;
DROP TRIGGER add_backlog ON repositories;
DROP FUNCTION delete_work_item(uuid, uuid, text);
DROP TABLE backlog_history, item_waits, requests, item_comments, item_questions, item_criteria, item_assignees, item_relations;
ALTER TABLE work_items
    DROP CONSTRAINT work_items_type_check,
    DROP COLUMN number, DROP COLUMN version, DROP COLUMN parent_id, DROP COLUMN milestone_id, DROP COLUMN for_person, DROP COLUMN labels,
    DROP COLUMN priority, DROP COLUMN rank, DROP COLUMN due_date, DROP COLUMN plan, DROP COLUMN notes, DROP COLUMN final_summary,
    DROP COLUMN "references", DROP COLUMN documentation, DROP COLUMN decisions, DROP COLUMN changed_files, DROP COLUMN decline_reason,
    DROP COLUMN taken_by, DROP COLUMN taken_at, DROP COLUMN released_at, DROP COLUMN released_by, DROP COLUMN release_type, DROP COLUMN release_mode,
    DROP CONSTRAINT item_of_repository;
-- The older schema knows one type, and a person for every item.
UPDATE work_items SET type = 'bug_fix', created_by = coalesce(created_by, (SELECT id FROM people ORDER BY created_at, id LIMIT 1));
ALTER TABLE work_items
    ALTER COLUMN type SET NOT NULL,
    ALTER COLUMN created_by SET NOT NULL,
    ADD CONSTRAINT work_items_type_check CHECK (type IN ('bug_fix'));
COMMENT ON TABLE work_items IS 'What somebody asked for, and its state';
GRANT DELETE ON work_items TO tada_service;
DROP TABLE milestones, item_numbers, backlogs, actors;
DROP FUNCTION prepare_item(), next_version(), refuse_circle_of_parents(), refuse_circle_of_relations(), check_scope_of_wait(),
    log_backlog_row(), log_item_part(), add_backlog(), default_item_prefix(text), current_actor(), act_as(text, uuid, uuid, text), actor_id(text, uuid, uuid, text);
