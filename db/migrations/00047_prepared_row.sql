-- The prepared row: tada tests what main will be after each merge (TASK-30.2, ADR-0010).

-- +goose Up
CREATE TABLE row_places (
    run_id        uuid PRIMARY KEY REFERENCES runs ON DELETE CASCADE,
    repository_id uuid NOT NULL REFERENCES repositories,
    position      integer NOT NULL CHECK (position > 0),
    state         text NOT NULL CHECK (state IN ('testing', 'passed', 'ready', 'conflict', 'refused', 'broken')),
    reason        text NOT NULL DEFAULT '' CHECK (char_length(reason) <= 2000),
    -- The foreseen main before the change, and with it. Empty for a conflict.
    base_commit   text,
    base_tree     text,
    commit_hash   text,
    tree_hash     text,
    changed_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT conflict_has_no_tree CHECK ((state = 'conflict') = (tree_hash IS NULL)),
    CONSTRAINT all_or_nothing CHECK (num_nulls(base_commit, base_tree, commit_hash, tree_hash) IN (0, 4))
);
CREATE INDEX ON row_places (repository_id, position);
COMMENT ON TABLE row_places IS 'The row of the open changes of a repository as it is now: each on the main that is foreseen after the merges before it. integrations writes it anew in each round';
COMMENT ON COLUMN row_places.state IS 'testing: the gates have not decided. passed: they let it go on. ready: the pull request has the main of now too. conflict, refused, broken: left out of the row, and reason says why';

CREATE TABLE row_checks (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    run_id      uuid NOT NULL REFERENCES runs ON DELETE CASCADE,
    number      integer NOT NULL CHECK (number > 0), -- in the run; also the attempt of its steps row-baseline and row-gates
    base_commit text NOT NULL,
    base_tree   text NOT NULL,
    commit_hash text NOT NULL,
    tree_hash   text NOT NULL,
    image       text NOT NULL,
    environment text NOT NULL, -- hash of the snapshot
    status      text NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'passed', 'refused', 'broken', 'error', 'stopped')),
    reason      text NOT NULL DEFAULT '' CHECK (char_length(reason) <= 2000),
    started_at  timestamptz NOT NULL DEFAULT now(),
    ended_at    timestamptz,
    UNIQUE (run_id, number),
    CONSTRAINT ended_has_time CHECK ((status = 'running') = (ended_at IS NULL))
);
CREATE INDEX ON row_checks (tree_hash);
-- For the whole installation, because the server has memory for few sandboxes.
CREATE UNIQUE INDEX one_row_check_at_a_time ON row_checks ((true)) WHERE status = 'running';
COMMENT ON TABLE row_checks IS 'What the gates said about a change on a foreseen main';
COMMENT ON COLUMN row_checks.status IS 'broken: the foreseen main does not pass its own checks. error: the gates could not work. stopped: the row does not need the answer any more';

-- +goose Down
DROP TABLE row_checks;
DROP TABLE row_places;
