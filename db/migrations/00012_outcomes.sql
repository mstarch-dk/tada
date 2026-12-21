-- What became of merged changes (TASK-11, ADR-0018). integrations reads the
-- product's main and its merged pull requests, and keeps here only what fixed
-- patterns found in them: hashes, numbers and logins, never text.

-- +goose Up
CREATE TABLE outcome_signals (
    id                  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    repository_id       uuid NOT NULL REFERENCES repositories,
    -- revert: "This reverts commit <sha>" on main, or "Reverts #<n>" in a merged
    -- pull request. blame: "Caused-by: #<n>" in a merged pull request.
    kind                text NOT NULL CHECK (kind IN ('revert', 'blame')),
    -- Where it was found: a commit on main, or a merged pull request.
    commit_sha          text CHECK (commit_sha ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    pull_request_number integer CHECK (pull_request_number > 0),
    -- What it put on main. Signals that share a commit are one revert.
    commits             text[] NOT NULL DEFAULT '{}',
    -- What it names: commits, and pull requests by their number.
    target_commits      text[] NOT NULL DEFAULT '{}',
    target_pulls        integer[] NOT NULL DEFAULT '{}',
    -- The author of a pull request, and whether GitHub said that they may write.
    author              text CHECK (author ~ '^[A-Za-z0-9][A-Za-z0-9-]{0,38}(\[bot\])?$'),
    author_can_write    boolean,
    occurred_at         timestamptz NOT NULL, -- when it came on main
    event_id            bigint NOT NULL REFERENCES events,
    -- Worked out again in each round, from all signals of the repository.
    link                text NOT NULL DEFAULT 'none' CHECK (link IN ('exact', 'uncertain', 'cancelled', 'none')),
    link_reason         text NOT NULL DEFAULT '' CHECK (char_length(link_reason) <= 500), -- tada's words
    promotion_id        uuid REFERENCES promotions ON DELETE SET NULL,
    CONSTRAINT one_source CHECK ((commit_sha IS NULL) <> (pull_request_number IS NULL)),
    CONSTRAINT blame_from_pull CHECK (kind = 'revert' OR pull_request_number IS NOT NULL)
);
CREATE UNIQUE INDEX outcome_signal_once ON outcome_signals (repository_id, kind, coalesce(commit_sha, ''), coalesce(pull_request_number, 0));
CREATE INDEX ON outcome_signals (promotion_id);
COMMENT ON TABLE outcome_signals IS 'Reverts and blames found on the product, with the promotion they are linked to; no text of them';

-- How far integrations has read each product.
CREATE TABLE outcome_watch (
    repository_id uuid PRIMARY KEY REFERENCES repositories,
    main_commit   text NOT NULL CHECK (main_commit ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    pulls_until   timestamptz NOT NULL, -- pull requests changed before this were read
    watched_at    timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE outcome_watch IS 'Up to which commit and time integrations has read the main branch and the pull requests of a product';

-- A row from the merge on, so that each merge counts in the revert rate.
INSERT INTO outcome_metrics (promotion_id) SELECT id FROM promotions WHERE status = 'merged' ON CONFLICT DO NOTHING;

-- +goose Down
DROP TABLE outcome_watch;
DROP TABLE outcome_signals;
