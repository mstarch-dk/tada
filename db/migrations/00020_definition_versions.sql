-- Versions of the definitions from platform-config, and which of them a run used
-- (TASK-21.4, ADR-0036).

-- +goose Up
CREATE TABLE definition_versions (
    version    integer PRIMARY KEY CHECK (version > 0),
    -- Of all files together; internal/platformconfig says how.
    sha256     text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    commit_sha text NOT NULL CHECK (commit_sha ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    -- Content by path. In one row, so that nobody can add a file to a version.
    files      jsonb NOT NULL CHECK (jsonb_typeof(files) = 'object' AND octet_length(files::text) <= 4194304),
    -- What was signed, with the signature. Whoever reads a version checks it.
    signed     text NOT NULL CHECK (octet_length(signed) BETWEEN 1 AND 16384),
    created_at timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE definition_versions IS 'The definitions from platform-config as the owner released them. Never changed; the highest version is the current one';
REVOKE UPDATE, DELETE ON definition_versions FROM tada_service;

-- [{"kind", "name", "sha256", "version"}]. Without a version, the definition was
-- the one in tada_version, and no released version has it.
ALTER TABLE run_manifests ADD COLUMN definitions jsonb NOT NULL DEFAULT '[]'
    CHECK (jsonb_typeof(definitions) = 'array' AND octet_length(definitions::text) <= 65536);

-- +goose Down
ALTER TABLE run_manifests DROP COLUMN definitions;
DROP TABLE definition_versions;
