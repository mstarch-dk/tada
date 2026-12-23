-- The token of an assistant no longer ends with a login (TASK-29.4, ADR-0038).

-- +goose Up
ALTER TABLE assistant_tokens DROP COLUMN logged_in_at;
COMMENT ON TABLE assistant_tokens IS 'The assistants of people. internal/auth/assistants.go says how long a token lives';

-- +goose Down
-- As if the token was made at the login.
ALTER TABLE assistant_tokens ADD COLUMN logged_in_at timestamptz;
UPDATE assistant_tokens SET logged_in_at = created_at;
ALTER TABLE assistant_tokens ALTER COLUMN logged_in_at SET NOT NULL;
COMMENT ON TABLE assistant_tokens IS 'The assistants of people. A token ends 12 hours after the login that made it or 1 hour after the last use';
