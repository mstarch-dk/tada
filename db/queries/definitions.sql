-- name: CreateDefinitionVersion :execrows
WITH added AS (
    INSERT INTO definition_versions (version, sha256, commit_sha, files, signed) VALUES ($1, $2, $3, $4, $5)
    ON CONFLICT (version) DO NOTHING
    RETURNING version, sha256, commit_sha
)
INSERT INTO events (type, service, data)
SELECT 'definitions.released', 'orchestrator-worker', jsonb_build_object('version', version, 'sha256', sha256, 'commit', commit_sha) FROM added;

-- name: ListDefinitionVersions :many
-- Without the contents, the newest first.
SELECT version, sha256, commit_sha, signed, created_at FROM definition_versions ORDER BY version DESC;

-- name: GetDefinitionVersion :one
SELECT * FROM definition_versions WHERE version = $1;
