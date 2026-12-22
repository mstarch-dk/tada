-- Typed artifacts between steps, and which step may read which (TASK-21.6, ADR-0033).

-- +goose Up
-- True unless somebody knows better: also for old rows, and for what is written
-- outside internal/artifact, such as patches and reports.
ALTER TABLE artifacts ADD COLUMN untrusted boolean NOT NULL DEFAULT true;
-- The kinds that steps hand to each other. A step makes one of each, and a
-- repeated write finds the first. Other types are not limited.
CREATE UNIQUE INDEX one_of_each_kind ON artifacts (step_id, type)
    WHERE type IN ('plan', 'reproduction-test', 'diff', 'review-findings', 'gate-results', 'questions');
-- Services can only add. delete_expired_run still deletes them, with the rights
-- of the owner.
REVOKE UPDATE, DELETE ON artifacts FROM tada_service;
COMMENT ON TABLE artifacts IS 'What a step produced: patches, reports, evidence. Never changed. The content is in object storage';

-- NULL: the inputs of the step are not fixed, so it can read and write none of
-- these kinds.
ALTER TABLE steps ADD COLUMN untrusted boolean;

CREATE TABLE step_inputs (
    -- Both go when their run is deleted (ADR-0027).
    step_id     uuid NOT NULL REFERENCES steps ON DELETE CASCADE,
    type        text NOT NULL CHECK (char_length(type) <= 100),
    -- The newest of its kind when the step began. NULL: there was none, or it is
    -- a text of people, which is not an artifact here.
    artifact_id uuid REFERENCES artifacts ON DELETE CASCADE,
    PRIMARY KEY (step_id, type)
);
CREATE INDEX ON step_inputs (artifact_id);
COMMENT ON TABLE step_inputs IS 'What the definition of a step lets it read, and which artifact it got. Nothing else can be read';
REVOKE UPDATE, DELETE ON step_inputs FROM tada_service;

-- +goose Down
DROP TABLE step_inputs;
ALTER TABLE steps DROP COLUMN untrusted;
COMMENT ON TABLE artifacts IS 'What a step produced: patches, reports, evidence. The content is in object storage';
GRANT UPDATE, DELETE ON artifacts TO tada_service;
DROP INDEX one_of_each_kind;
ALTER TABLE artifacts DROP COLUMN untrusted;
