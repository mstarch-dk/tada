-- Pull requests of people name and complete items (TASK-29.5, ADR-0038).
-- integrations reads the lines "Item: MR-12" and "Completes: MR-12" in merged
-- pull requests, and keeps here only numbers, a login and what it did.

-- +goose Up
-- One row for each line, so that a second look changes nothing, also after a
-- person has opened the item again.
CREATE TABLE item_pulls (
    repository_id       uuid NOT NULL REFERENCES repositories,
    pull_request_number integer NOT NULL CHECK (pull_request_number > 0),
    -- As it is in the line. Perhaps no item has it, so it is no foreign key.
    item_number         text NOT NULL CHECK (item_number ~ '^[A-Z][A-Z0-9]*-[0-9]{1,9}([.][0-9]{1,9})*$' AND char_length(item_number) <= 60),
    completes           boolean NOT NULL,
    author              text CHECK (author ~ '^[A-Za-z0-9][A-Za-z0-9-]{0,38}(\[bot\])?$'),
    merged_at           timestamptz NOT NULL,
    -- linked: the item has a link to the pull request. completed: it is done
    -- too. waits: tada works on the item, and it is done as soon as tada does
    -- not. declined: only linked, because a person declined the item.
    result              text NOT NULL CHECK (result IN ('linked', 'completed', 'waits', 'declined', 'no_item', 'no_write_access')),
    recorded_at         timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (repository_id, pull_request_number, item_number, completes),
    CONSTRAINT only_completing_can_wait CHECK (completes OR result NOT IN ('completed', 'waits', 'declined')),
    CONSTRAINT known_author_has_access CHECK (author IS NOT NULL OR result = 'no_write_access')
);
CREATE INDEX ON item_pulls (repository_id) WHERE result = 'waits';
COMMENT ON TABLE item_pulls IS 'The items that merged pull requests of people name or complete, and what tada did about it; no text of them';

CREATE TABLE item_pull_watch (
    repository_id uuid PRIMARY KEY REFERENCES repositories ON DELETE CASCADE, -- only a place to go on from
    since         timestamptz NOT NULL, -- pull requests merged before this do not count
    pulls_until   timestamptz NOT NULL, -- those changed before this were read
    watched_at    timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE item_pull_watch IS 'Up to which time integrations has read the pull requests of a product for lines about items';

-- The name of a branch has the number of the item from now on. NULL is a
-- promotion from before that, or of an older service: tada/<run id>.
ALTER TABLE promotions ADD COLUMN branch text CHECK (char_length(branch) BETWEEN 1 AND 200);

-- +goose Down
ALTER TABLE promotions DROP COLUMN branch;
DROP TABLE item_pull_watch, item_pulls;
