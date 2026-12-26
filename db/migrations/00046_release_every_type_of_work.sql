-- Every type of work of the general pipeline can be released (TASK-21.23, step D).

-- +goose Up
ALTER TABLE work_items DROP CONSTRAINT work_items_release_type_check;
ALTER TABLE work_items ADD CONSTRAINT work_items_release_type_check CHECK (release_type IN ('bug_fix', 'small_feature', 'test_addition', 'refactoring'));

-- A run with a reviewer can cost 1 euro without being unusual. The owner decided the
-- new amount on 2026-12-25 (ADR-0026). Another one that somebody has set stays.
ALTER TABLE run_controls ALTER COLUMN unusual_cost_microeuro SET DEFAULT 1500000;
UPDATE run_controls SET unusual_cost_microeuro = 1500000 WHERE unusual_cost_microeuro = 1000000 AND run_cost_microeuro >= 1500000;

-- +goose Down
UPDATE run_controls SET unusual_cost_microeuro = 1000000 WHERE unusual_cost_microeuro = 1500000;
ALTER TABLE run_controls ALTER COLUMN unusual_cost_microeuro SET DEFAULT 1000000;
-- An older tada can release only a bug fix. These items need a new decision.
UPDATE work_items SET released_at = NULL, released_by = NULL, release_type = NULL, release_mode = NULL WHERE release_type <> 'bug_fix';
ALTER TABLE work_items DROP CONSTRAINT work_items_release_type_check;
ALTER TABLE work_items ADD CONSTRAINT work_items_release_type_check CHECK (release_type IN ('bug_fix'));
