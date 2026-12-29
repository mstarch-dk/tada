-- An administrator changes four limits on the page Limits, up to a ceiling that
-- only the command on the server sets (TASK-58, ADR-0026).

-- +goose Up
ALTER TABLE run_controls
    ADD COLUMN open_changes integer NOT NULL DEFAULT 10 CHECK (open_changes > 0), -- of a repository at the same time (ADR-0040)
    ADD COLUMN day_cost_ceiling_microeuro bigint NOT NULL DEFAULT 10000000,
    ADD COLUMN planning_cost_ceiling_microeuro bigint NOT NULL DEFAULT 1000000,
    ADD COLUMN runs_at_once_ceiling integer NOT NULL DEFAULT 2,
    ADD COLUMN open_changes_ceiling integer NOT NULL DEFAULT 10;
-- What the server administrator allowed until now is the ceiling.
UPDATE run_controls SET day_cost_ceiling_microeuro = day_cost_microeuro, planning_cost_ceiling_microeuro = planning_cost_microeuro, runs_at_once_ceiling = runs_at_once;
ALTER TABLE run_controls
    ADD CONSTRAINT day_cost_below_ceiling CHECK (day_cost_microeuro <= day_cost_ceiling_microeuro),
    ADD CONSTRAINT planning_cost_below_ceiling CHECK (planning_cost_microeuro <= planning_cost_ceiling_microeuro),
    ADD CONSTRAINT runs_at_once_below_ceiling CHECK (runs_at_once <= runs_at_once_ceiling),
    ADD CONSTRAINT open_changes_below_ceiling CHECK (open_changes <= open_changes_ceiling);
COMMENT ON COLUMN run_controls.day_cost_ceiling_microeuro IS 'api can change the four limits that have a ceiling, and no ceiling (threat T24)';

GRANT UPDATE (day_cost_microeuro, planning_cost_microeuro, runs_at_once, open_changes) ON run_controls TO tada_api;
GRANT UPDATE (open_changes, day_cost_ceiling_microeuro, planning_cost_ceiling_microeuro, runs_at_once_ceiling, open_changes_ceiling) ON run_controls TO tada_orchestrator_worker;

-- +goose Down
REVOKE UPDATE (day_cost_microeuro, planning_cost_microeuro, runs_at_once) ON run_controls FROM tada_api;
ALTER TABLE run_controls
    DROP COLUMN open_changes,
    DROP COLUMN day_cost_ceiling_microeuro,
    DROP COLUMN planning_cost_ceiling_microeuro,
    DROP COLUMN runs_at_once_ceiling,
    DROP COLUMN open_changes_ceiling;
