-- Tokens for the assistants of people (TASK-29.4, ADR-0038).

-- +goose Up

-- Apart from sessions on purpose: whoever looks for the session of a person,
-- also an older version of the API, does not find the token of an assistant.
CREATE TABLE assistant_tokens (
    id           uuid PRIMARY KEY DEFAULT uuidv7(),
    -- Only the hash: who reads the database cannot use a token.
    token_sha256 bytea NOT NULL UNIQUE CHECK (octet_length(token_sha256) = 32),
    person_id    uuid NOT NULL REFERENCES people, -- for whom the assistant acts
    name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 60),
    -- That of the session with which it was made, so that a token does not make a login last longer.
    logged_in_at timestamptz NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz NOT NULL DEFAULT now(),
    -- The history of the backlog names an assistant by its person and name.
    CONSTRAINT one_assistant_of_a_name UNIQUE (person_id, name)
);
COMMENT ON TABLE assistant_tokens IS 'The assistants of people. A token ends 12 hours after the login that made it or 1 hour after the last use';

-- +goose Down
DROP TABLE assistant_tokens;
