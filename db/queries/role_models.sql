-- name: ListRoleModels :many
-- What counts for one repository. Its own line comes before the one for all.
SELECT role, model FROM role_models WHERE repository_id = @repository_id::uuid OR repository_id IS NULL ORDER BY role, repository_id NULLS LAST;

-- name: ListAllRoleModels :many
SELECT m.role, m.model, m.set_at, coalesce(r.staging_name, '')::text AS repository, coalesce(p.login, '')::text AS set_by
FROM role_models m
LEFT JOIN repositories r ON r.id = m.repository_id
LEFT JOIN people p ON p.id = m.set_by
ORDER BY m.role, r.staging_name NULLS FIRST;

-- name: GetRoleModel :one
SELECT model FROM role_models WHERE repository_id IS NOT DISTINCT FROM sqlc.narg(repository_id)::uuid AND role = @role;

-- name: SetRoleModel :exec
INSERT INTO role_models (repository_id, role, model, set_by) VALUES (sqlc.narg(repository_id), @role, @model, @set_by)
ON CONFLICT (repository_id, role) DO UPDATE SET model = excluded.model, set_by = excluded.set_by, set_at = now();

-- name: DeleteRoleModel :exec
DELETE FROM role_models WHERE repository_id IS NOT DISTINCT FROM sqlc.narg(repository_id)::uuid AND role = @role;
