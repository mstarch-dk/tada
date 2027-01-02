-- Work without an approval in tada (ADR-0040): internal/unattended.

-- name: SetProductLook :one
-- A look that saw everything. Returns whether the repository has a permission,
-- and what the look before it found.
WITH before AS (SELECT l.obstacles, l.refusals FROM product_looks l WHERE l.repository_id = @repository_id)
INSERT INTO product_looks (repository_id, looked_at, private, rules_changed_at, obstacles, refusals, lacks)
VALUES (@repository_id, @looked_at, @private, sqlc.narg(rules_changed_at), @obstacles, @refusals::text[], @lacks)
ON CONFLICT (repository_id) DO UPDATE SET looked_at = excluded.looked_at, private = excluded.private,
    rules_changed_at = excluded.rules_changed_at, obstacles = excluded.obstacles, refusals = excluded.refusals, lacks = excluded.lacks, failure = NULL, failed_at = NULL
RETURNING (EXISTS (SELECT FROM unattended_permissions p WHERE p.repository_id = @repository_id AND p.ended_at IS NULL))::boolean AS allowed,
    coalesce((SELECT b.obstacles FROM before b), '{}')::text[] AS before,
    coalesce((SELECT b.refusals FROM before b), '{}')::text[] AS refused_before;

-- name: SetProductLookFailed :exec
-- What was seen before stays, and gets too old.
INSERT INTO product_looks (repository_id, failure, failed_at) VALUES (@repository_id, @failure::text, now())
ON CONFLICT (repository_id) DO UPDATE SET failure = excluded.failure, failed_at = excluded.failed_at;

-- name: HasProductLookSince :one
-- Also one that failed. One from before the hard minimum does not count.
SELECT EXISTS (SELECT FROM product_looks WHERE repository_id = @repository_id
    AND greatest(CASE WHEN refusals IS NOT NULL THEN looked_at END, failed_at) > @since::timestamptz)::boolean;

-- name: GetMinimum :one
-- Whether the hard minimum of a product host is met (ADR-0054). known is false if the
-- last look failed, is older than since, or did not ask.
SELECT coalesce(l.refusals, '{}')::text[] AS refusals,
       (l.refusals IS NOT NULL AND l.failure IS NULL AND l.looked_at > @since::timestamptz)::boolean AS known
FROM product_looks l WHERE l.repository_id = @repository_id;

-- name: GetUnattended :one
SELECT r.id, r.staging_name, r.product_name,
       l.looked_at, coalesce(l.private, false)::boolean AS private, l.rules_changed_at, coalesce(l.obstacles, '{}')::text[] AS obstacles, l.failure,
       coalesce(l.refusals, '{}')::text[] AS refusals, coalesce(l.lacks, '{}')::text[] AS lacks,
       p.id AS permission_id, p.allowed_at, p.reason, coalesce(p.private, false)::boolean AS allowed_private, coalesce(a.login, '')::text AS allowed_by,
       (r.id IN (SELECT o.repository_id FROM only_public_items o))::boolean AS only_public,
       (SELECT count(*) FROM work_items w WHERE w.repository_id = r.id AND w.released_at IS NOT NULL AND w.state = 'ready' AND NOT w.public)::integer AS unmarked
FROM repositories r LEFT JOIN product_looks l ON l.repository_id = r.id
LEFT JOIN unattended_permissions p ON p.repository_id = r.id AND p.ended_at IS NULL LEFT JOIN people a ON a.id = p.allowed_by
WHERE r.id = $1;

-- name: ListUnattended :many
-- As GetUnattended, for the repositories on a git host (ListRepositories).
SELECT r.id, r.staging_name, r.product_name,
       l.looked_at, coalesce(l.private, false)::boolean AS private, l.rules_changed_at, coalesce(l.obstacles, '{}')::text[] AS obstacles, l.failure,
       coalesce(l.refusals, '{}')::text[] AS refusals, coalesce(l.lacks, '{}')::text[] AS lacks,
       p.id AS permission_id, p.allowed_at, p.reason, coalesce(p.private, false)::boolean AS allowed_private, coalesce(a.login, '')::text AS allowed_by,
       (r.id IN (SELECT o.repository_id FROM only_public_items o))::boolean AS only_public,
       (SELECT count(*) FROM work_items w WHERE w.repository_id = r.id AND w.released_at IS NOT NULL AND w.state = 'ready' AND NOT w.public)::integer AS unmarked
FROM repositories r LEFT JOIN product_looks l ON l.repository_id = r.id
LEFT JOIN unattended_permissions p ON p.repository_id = r.id AND p.ended_at IS NULL LEFT JOIN people a ON a.id = p.allowed_by
WHERE r.staging_name LIKE '%/%' ORDER BY r.staging_name;

-- name: AllowUnattended :exec
-- After EndUnattended, if there is a permission already.
INSERT INTO unattended_permissions (repository_id, allowed_by, reason, private) VALUES ($1, $2, $3, $4);

-- name: EndUnattended :execrows
UPDATE unattended_permissions SET ended_at = now() WHERE repository_id = $1 AND ended_at IS NULL;

-- name: MayAgentsRead :one
-- Whether the agents of its repository may get an item.
SELECT (w.public OR w.repository_id NOT IN (SELECT o.repository_id FROM only_public_items o))::boolean AS readable FROM work_items w WHERE w.id = $1;
