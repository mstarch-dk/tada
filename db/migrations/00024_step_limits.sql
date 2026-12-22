-- The budget of an agent, for each of its steps (TASK-21.26, ADR-0026).

-- +goose Up
-- NULL: only the limits of the run count. model-gateway takes the lower one.
ALTER TABLE steps
    ADD COLUMN cost_limit_microeuro bigint CHECK (cost_limit_microeuro > 0),
    ADD COLUMN call_limit integer CHECK (call_limit > 0); -- calls of the model

-- +goose Down
ALTER TABLE steps
    DROP COLUMN cost_limit_microeuro,
    DROP COLUMN call_limit;
