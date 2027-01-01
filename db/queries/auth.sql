-- name: SavePerson :one
INSERT INTO people (issuer, subject, login) VALUES ($1, $2, $3)
ON CONFLICT (issuer, subject) DO UPDATE SET login = excluded.login
RETURNING id;

-- name: ListPeople :many
-- Only those of one issuer: the others cannot log in.
SELECT p.id, p.login,
       ARRAY(SELECT b.role FROM role_bindings b WHERE b.person_id = p.id)::text[] AS roles
FROM people p
WHERE p.issuer = $1
ORDER BY p.login, p.id;

-- name: CountRoles :one
SELECT count(*) FROM role_bindings WHERE person_id = $1;

-- name: GrantRole :execrows
-- granted_by is NULL for a role from the configuration.
INSERT INTO role_bindings (person_id, role, granted_by)
SELECT p.id, @role, sqlc.narg(granted_by) FROM people p WHERE p.id = @person_id AND p.issuer = @issuer
ON CONFLICT DO NOTHING;

-- name: RevokeRole :execrows
DELETE FROM role_bindings b USING people p
WHERE p.id = b.person_id AND p.issuer = @issuer AND b.person_id = @person_id AND b.role = @role;

-- name: CreateSession :exec
INSERT INTO sessions (token_sha256, person_id) VALUES ($1, $2);

-- name: UseSession :one
-- Finds a session that has not ended, and counts this as its last use, unless a
-- page asks by itself: an open page must not keep an unused session alive. Roles
-- are read each time, so that removing one takes effect at once. A session of
-- another issuer does not count: after a change from the development login to
-- Dex, the old ones are worth nothing. DeleteEndedSessions has the same limits.
UPDATE sessions s SET last_used_at = CASE WHEN @unattended::boolean THEN s.last_used_at ELSE now() END
FROM people p
WHERE s.token_sha256 = @token_sha256 AND p.id = s.person_id AND p.issuer = @issuer
  AND s.logged_in_at > now() - @life::interval AND s.last_used_at > now() - @unused::interval
RETURNING p.id AS person_id, p.login,
          ARRAY(SELECT b.role FROM role_bindings b WHERE b.person_id = p.id)::text[] AS roles;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_sha256 = $1;

-- name: DeleteEndedSessions :exec
DELETE FROM sessions
WHERE logged_in_at <= now() - @life::interval OR last_used_at <= now() - @unused::interval;

-- name: WriteEvent :exec
INSERT INTO events (type, service, person_id, repository_id, work_item_id, run_id, data)
VALUES (@type, @service, sqlc.narg(person_id), sqlc.narg(repository_id), sqlc.narg(work_item_id), sqlc.narg(run_id), @data);

-- name: GetTiesToRun :one
-- What a person had to do with a run that they want to approve, and whether
-- somebody else could approve it.
-- A round of a review goes on with the change of other runs, so those count too.
SELECT EXISTS (SELECT FROM runs m WHERE m.id = ANY (made.by) AND m.started_by = @person_id)::boolean AS started,
       EXISTS (SELECT FROM events e WHERE e.run_id = ANY (made.by) AND e.person_id = @person_id
                  AND e.type = ANY(@steering::text[])) AS steered,
       EXISTS (SELECT FROM role_bindings b JOIN people other ON other.id = b.person_id
                WHERE b.role IN ('approver', 'admin') AND other.id <> @person_id
                  AND other.issuer = (SELECT me.issuer FROM people me WHERE me.id = @person_id)) AS others
FROM runs r CROSS JOIN LATERAL (SELECT r.id || ARRAY(SELECT unnest(ARRAY[d.of_run_id, d.first_run_id]) FROM review_rounds d WHERE d.run_id = r.id) AS by) made
WHERE r.id = @run_id;

-- name: CreateApproval :one
INSERT INTO approvals (run_id, tree_hash, decision, reason, is_exception, decided_by, in_spite_of)
VALUES ($1, $2, $3, $4, $5, $6, @in_spite_of::text[])
RETURNING id;

-- name: CreateAssistantToken :one
-- Only with the session of a person: the token of an assistant is not in this
-- table, so it cannot make another one.
INSERT INTO assistant_tokens (token_sha256, person_id, name)
SELECT @token_sha256, s.person_id, @name FROM sessions s WHERE s.token_sha256 = @session_sha256
RETURNING *;

-- name: UseAssistantToken :one
-- As UseSession, with limits of its own. The roles are those of the person.
UPDATE assistant_tokens t SET last_used_at = now()
FROM people p
WHERE t.token_sha256 = @token_sha256 AND p.id = t.person_id AND p.issuer = @issuer
  AND t.created_at > now() - @life::interval AND t.last_used_at > now() - @unused::interval
RETURNING p.id AS person_id, p.login, t.name,
          ARRAY(SELECT b.role FROM role_bindings b WHERE b.person_id = p.id)::text[] AS roles;

-- name: ListAssistantTokens :many
SELECT * FROM assistant_tokens
WHERE person_id = @person_id AND created_at > now() - @life::interval AND last_used_at > now() - @unused::interval
ORDER BY name;

-- name: EndAssistantToken :one
-- Only one of this person.
DELETE FROM assistant_tokens WHERE id = @id AND person_id = @person_id RETURNING name;

-- name: DeleteAssistantToken :exec
DELETE FROM assistant_tokens WHERE token_sha256 = $1;

-- name: DeleteEndedAssistantTokens :exec
DELETE FROM assistant_tokens
WHERE created_at <= now() - @life::interval OR last_used_at <= now() - @unused::interval;
