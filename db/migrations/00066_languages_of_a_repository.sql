-- Which languages the files of a repository are in (TASK-63.12). A person reads on a
-- page what tada can check there. api has no files of a repository, so integrations
-- counts them. Only these two get a right: nothing that decides about a change may
-- read it (ADR-0053).

-- +goose Up
CREATE TABLE repository_languages (
    repository_id uuid PRIMARY KEY REFERENCES repositories,
    commit_sha    text NOT NULL CHECK (commit_sha ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    counted_at    timestamptz NOT NULL DEFAULT now(),
    files         jsonb NOT NULL -- present.Files in internal/language: numbers and endings, no names of files
);
COMMENT ON TABLE repository_languages IS 'How many files of each language main of a repository has. Only for people to read';
GRANT SELECT ON repository_languages TO tada_api;
GRANT SELECT (repository_id), INSERT (repository_id, commit_sha, files), UPDATE (commit_sha, counted_at, files) ON repository_languages TO tada_integrations;

-- +goose Down
DROP TABLE repository_languages;
