-- Sessions of people who logged in (TASK-9, ADR-0019).

-- +goose Up
CREATE TABLE sessions (
    -- Only the hash: who reads the database cannot use a session.
    token_sha256 bytea PRIMARY KEY CHECK (octet_length(token_sha256) = 32),
    person_id    uuid NOT NULL REFERENCES people,
    logged_in_at timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE sessions IS 'Who is logged in. Ends 12 hours after the login or 1 hour after the last use';

-- +goose Down
DROP TABLE sessions;
