-- What the assistant of a person found in a change that waits for a decision
-- (TASK-21.37, ADR-0037). It is advice for the approver, and decides nothing.

-- +goose Up
CREATE TABLE handed_in_reviews (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    run_id      uuid NOT NULL REFERENCES runs ON DELETE CASCADE,
    tree_hash   text NOT NULL CHECK (tree_hash ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    person_id   uuid NOT NULL REFERENCES people,
    assistant   text CHECK (char_length(assistant) BETWEEN 1 AND 100),
    summary     text NOT NULL CHECK (char_length(summary) BETWEEN 1 AND 2000),
    findings    jsonb NOT NULL CHECK (jsonb_typeof(findings) = 'array'),
    not_checked text[] NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON handed_in_reviews (run_id);
COMMENT ON TABLE handed_in_reviews IS 'What the assistant of a person found in a change that waited for a decision. Advice for the approver: only api reads it, so it reaches no gate, no agent and no pull request';
COMMENT ON COLUMN handed_in_reviews.tree_hash IS 'The tree that the assistant looked at';
COMMENT ON COLUMN handed_in_reviews.person_id IS 'For whom the assistant works';
COMMENT ON COLUMN handed_in_reviews.assistant IS 'The name of its token. NULL: it came with the login of the person, so nobody knows which assistant it was';
COMMENT ON COLUMN handed_in_reviews.findings IS '[{"severity", "title", "explanation", "file", "line"}], without secrets of a known form';

-- No other service: a right here would let advice decide something.
GRANT SELECT, INSERT ON handed_in_reviews TO tada_api;

-- +goose Down
DROP TABLE handed_in_reviews;
