-- A gate can also end as warned (TASK-21.27, ADR-0034): the change does not meet
-- its rule and goes on all the same. The reviewer and the approver see it.

-- +goose Up
ALTER TABLE gate_results DROP CONSTRAINT gate_results_outcome_check;
ALTER TABLE gate_results ADD CONSTRAINT gate_results_outcome_check
    CHECK (outcome IN ('passed', 'failed', 'quarantined', 'warned', 'error'));

-- +goose Down
-- An older tada does not know the outcome, and must not take it for passed.
UPDATE gate_results SET outcome = 'error' WHERE outcome = 'warned';
ALTER TABLE gate_results DROP CONSTRAINT gate_results_outcome_check;
ALTER TABLE gate_results ADD CONSTRAINT gate_results_outcome_check
    CHECK (outcome IN ('passed', 'failed', 'quarantined', 'error'));
