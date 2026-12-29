-- Which changes tada's reviewer looks at (TASK-21.38, ADR-0039): the choice of a
-- person for the item, then the rules of the repository, then its default.

-- +goose Up
ALTER TABLE backlogs ADD COLUMN review_policy text NOT NULL DEFAULT 'never' CHECK (review_policy IN ('never', 'high_risk', 'always')),
    ADD COLUMN review_rules jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(review_rules) = 'array' AND length(review_rules::text) <= 20000);
COMMENT ON COLUMN backlogs.review_policy IS 'When tada''s reviewer looks at a change, if neither the item nor a rule says something else';
COMMENT ON COLUMN backlogs.review_rules IS 'Policies for a type of work or a label: [{"type" or "label", "policy"}]. The strictest that matches counts';

ALTER TABLE work_items ADD COLUMN review_policy text CHECK (review_policy IN ('never', 'high_risk', 'always', 'by_hand')),
    ADD COLUMN release_review text CHECK (release_review IN ('never', 'high_risk', 'always')),
    ADD COLUMN release_review_from text CHECK (length(release_review_from) <= 4100),
    ADD CONSTRAINT release_review_is_complete CHECK (num_nonnulls(release_review, release_review_from) IN (0, 2));
COMMENT ON COLUMN work_items.review_policy IS 'What somebody chose for this item. It wins over the repository. NULL: nobody chose';
COMMENT ON COLUMN work_items.release_review IS 'What the repository said at the last release, so that a label that changes later takes no review away. Only read while the item is released';

ALTER TABLE runs ADD COLUMN review_policy text CHECK (review_policy IN ('never', 'high_risk', 'always', 'by_hand')),
    ADD COLUMN review_from text CHECK (length(review_from) <= 4100),
    ADD COLUMN review_skipped_at timestamptz,
    ADD CONSTRAINT review_policy_is_complete CHECK (num_nonnulls(review_policy, review_from) IN (0, 2));
COMMENT ON COLUMN runs.review_policy IS 'Read when the gates have passed, so a change counts until then. NULL: a run from before, which needs a review if its pipeline has a reviewer, or one that only plans';
COMMENT ON COLUMN runs.review_from IS 'What decided the policy: item, run, type <type>, label <label> or repository';

COMMENT ON COLUMN runs.review_skipped_at IS 'The gates passed and no review was due, so the run ends without one and a stricter policy comes too late';

GRANT UPDATE (review_policy, review_rules) ON backlogs TO tada_api;
GRANT UPDATE (review_policy, release_review, release_review_from) ON work_items TO tada_api, tada_orchestrator_worker;
GRANT UPDATE (review_policy, review_from) ON runs TO tada_api;
GRANT UPDATE (review_skipped_at) ON runs TO tada_orchestrator_worker;

-- +goose Down
ALTER TABLE runs DROP COLUMN review_policy, DROP COLUMN review_from, DROP COLUMN review_skipped_at;
ALTER TABLE work_items DROP COLUMN review_policy, DROP COLUMN release_review, DROP COLUMN release_review_from;
ALTER TABLE backlogs DROP COLUMN review_policy, DROP COLUMN review_rules;
