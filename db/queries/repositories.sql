-- The repositories that tada knows, and their data levels. The row here is what
-- counts (ADR-0004): model-gateway reads it for each call.

-- name: ListDataLevels :many
-- Those on a git host, as ListRepositories.
SELECT staging_name, product_host, product_name, data_level, coalesce(data_level_set_by, '')::text AS set_by, data_level_set_at, coalesce(data_level_reason, '')::text AS reason,
       real_model_in_work, coalesce(real_model_set_by, '')::text AS real_model_set_by, real_model_set_at, coalesce(real_model_reason, '')::text AS real_model_reason
FROM repositories WHERE staging_name LIKE '%/%' ORDER BY staging_name;

-- name: FindRepositoryNames :many
-- Whoever has this name in staging, or this one on the same host. Git hosts do not tell capitals apart, and a
-- second row for the same code could have another level.
SELECT staging_name, product_host, product_name FROM repositories
WHERE lower(staging_name) = lower(@staging_name::text) OR product_host = @product_host AND lower(product_name) = lower(@product_name::text);

-- name: AddRepository :one
-- At the default level, none.
INSERT INTO repositories (staging_name, product_host, product_name) VALUES ($1, $2, $3) RETURNING id;

-- name: SetDataLevel :one
UPDATE repositories SET data_level = @data_level, data_level_set_by = @set_by::text, data_level_set_at = now(), data_level_reason = @reason::text
WHERE id = @id RETURNING staging_name, product_host, product_name, data_level_set_at;

-- name: SetRealModel :exec
-- Whether a real model may work in the general pipeline.
UPDATE repositories SET real_model_in_work = @allowed, real_model_set_by = @set_by::text, real_model_set_at = now(), real_model_reason = @reason::text
WHERE id = @id;

-- name: SetRepositoryLanguages :exec
-- Without "excluded", which would need the right to read what integrations may only write.
INSERT INTO repository_languages (repository_id, commit_sha, files) VALUES (@repository_id, @commit_sha, @files)
ON CONFLICT (repository_id) DO UPDATE SET commit_sha = @commit_sha, counted_at = now(), files = @files;

-- name: GetRepositoryLanguages :one
-- Only for people to read: what decides about a change never asks for it (ADR-0053).
SELECT r.product_host, r.product_name, l.commit_sha, l.counted_at, l.files
FROM repositories r LEFT JOIN repository_languages l ON l.repository_id = r.id WHERE r.staging_name = $1;
