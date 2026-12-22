-- A gate can also end as quarantined (TASK-21.7, ADR-0034): the change goes on,
-- but a test that a person has marked as unstable failed. The approver sees it.

-- +goose Up
ALTER TABLE gate_results DROP CONSTRAINT gate_results_outcome_check;
ALTER TABLE gate_results ADD CONSTRAINT gate_results_outcome_check
    CHECK (outcome IN ('passed', 'failed', 'quarantined', 'error'));

-- +goose Down
-- An older tada does not know the outcome, and must not take it for passed.
UPDATE gate_results SET outcome = 'error' WHERE outcome = 'quarantined';
ALTER TABLE gate_results DROP CONSTRAINT gate_results_outcome_check;
ALTER TABLE gate_results ADD CONSTRAINT gate_results_outcome_check
    CHECK (outcome IN ('passed', 'failed', 'error'));
