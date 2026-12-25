-- A person can approve a change in spite of some gates (TASK-21.32, ADR-0046).
-- The result stays failed. The approval names exactly the gates, with a reason.

-- +goose Up
ALTER TABLE gate_results ADD COLUMN for_person boolean NOT NULL DEFAULT false
    CONSTRAINT only_a_failure_is_for_a_person CHECK (NOT for_person OR outcome = 'failed');
COMMENT ON COLUMN gate_results.for_person IS 'The gate failed, and its definition lets a person approve the change in spite of it';
ALTER TABLE approvals ADD COLUMN in_spite_of text[] NOT NULL DEFAULT '{}';
ALTER TABLE approvals ADD CONSTRAINT in_spite_of_has_reason
    CHECK (cardinality(in_spite_of) = 0 OR decision = 'approved' AND reason IS NOT NULL);
COMMENT ON COLUMN approvals.in_spite_of IS 'The gates that failed for this tree, and that the person accepted';

-- +goose Down
-- An older tada refuses such a change, because its gate has not passed.
ALTER TABLE approvals DROP COLUMN in_spite_of;
ALTER TABLE gate_results DROP COLUMN for_person;
