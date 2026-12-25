-- The check before a release (TASK-21.14).

-- +goose Up
-- The type of work of ADR-0006 that a run did, so that later runs of that type can
-- be estimated. NULL: it did none, such as one that plans or measures.
ALTER TABLE runs ADD COLUMN work_type text CHECK (work_type IN ('bug_fix', 'small_feature', 'test_addition', 'refactoring', 'dependency_upgrade'));
-- Until now every run with an agent that changes code fixed a bug.
UPDATE runs SET work_type = 'bug_fix' WHERE settings ? 'executor' AND coalesce(settings->>'pipeline', '') = '';

-- A person said that the rules which found refused work in the text are wrong. The
-- history has who and when, as for every column of an item.
ALTER TABLE work_items ADD COLUMN rule_wrong jsonb
    CHECK (rule_wrong ?& ARRAY['rules', 'reason', 'text_sha256'] AND octet_length(rule_wrong::text) <= 16384);

-- +goose Down
ALTER TABLE work_items DROP COLUMN rule_wrong;
ALTER TABLE runs DROP COLUMN work_type;
