-- A session lasts longer (TASK-57, ADR-0019).

-- +goose Up
-- Those that ended under the old limits stay ended: a row stays until the next
-- login of anybody, and the new limits would bring it back to life.
DELETE FROM sessions
WHERE logged_in_at <= now() - interval '12 hours' OR last_used_at <= now() - interval '1 hour';
COMMENT ON TABLE sessions IS 'Who is logged in. internal/auth/sessions.go says how long a session lasts';

-- +goose Down
COMMENT ON TABLE sessions IS 'Who is logged in. Ends 12 hours after the login or 1 hour after the last use';
