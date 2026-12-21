-- Limits, waiting, pauses and signs of life of runs (TASK-12.14, ADR-0026).

-- +goose Up
CREATE TABLE run_controls (
    one                    boolean PRIMARY KEY DEFAULT true CHECK (one), -- there is only one row
    -- ADR-0026 has the reasons for the numbers.
    run_cost_microeuro     bigint NOT NULL DEFAULT 2000000 CHECK (run_cost_microeuro > 0),
    unusual_cost_microeuro bigint NOT NULL DEFAULT 1000000 CHECK (unusual_cost_microeuro > 0),
    day_cost_microeuro     bigint NOT NULL DEFAULT 10000000,
    runs_at_once           integer NOT NULL DEFAULT 2 CHECK (runs_at_once > 0),
    step_limit             integer NOT NULL DEFAULT 150 CHECK (step_limit > 0),
    try_seconds            integer NOT NULL DEFAULT 2700 CHECK (try_seconds > 0),
    quiet_seconds          integer NOT NULL DEFAULT 1200 CHECK (quiet_seconds > 0),
    run_seconds            integer NOT NULL DEFAULT 14400 CHECK (run_seconds > 0),
    lost_seconds           integer NOT NULL DEFAULT 5400 CHECK (lost_seconds > 0),
    failures_in_a_row      integer NOT NULL DEFAULT 3 CHECK (failures_in_a_row > 0),
    -- A pause of everything: no run begins.
    paused_at              timestamptz,
    paused_reason          text CHECK (char_length(paused_reason) <= 2000),
    CONSTRAINT a_run_fits_in_a_day CHECK (day_cost_microeuro >= run_cost_microeuro),
    CONSTRAINT everything_pause_has_reason CHECK ((paused_at IS NULL) = (paused_reason IS NULL))
);
COMMENT ON TABLE run_controls IS 'One row with the limits for runs, and the pause of everything. Whoever lets a run begin locks it';
INSERT INTO run_controls DEFAULT VALUES;
REVOKE INSERT, DELETE ON run_controls FROM tada_service;

ALTER TABLE repositories
    ADD COLUMN paused_at timestamptz,
    ADD COLUMN paused_reason text CHECK (char_length(paused_reason) <= 2000),
    -- Failures before this time do not count for the next pause.
    ADD COLUMN failures_count_from timestamptz NOT NULL DEFAULT '-infinity',
    ADD CONSTRAINT pause_has_reason CHECK ((paused_at IS NULL) = (paused_reason IS NULL));

-- A run keeps the limits that it began with. NULL in admitted_at: it waits.
ALTER TABLE runs
    ADD COLUMN admitted_at timestamptz,
    ADD COLUMN deadline timestamptz,
    ADD COLUMN step_limit integer NOT NULL DEFAULT 150 CHECK (step_limit > 0), -- calls of the model in one try
    ADD COLUMN try_seconds integer NOT NULL DEFAULT 2700 CHECK (try_seconds > 0),
    ADD COLUMN quiet_seconds integer NOT NULL DEFAULT 1200 CHECK (quiet_seconds > 0),
    ADD CONSTRAINT admitted_has_deadline CHECK ((admitted_at IS NULL) = (deadline IS NULL));
UPDATE runs SET admitted_at = now(), deadline = now() + interval '4 hours' WHERE status = 'running';

ALTER TABLE agent_runs ADD COLUMN progress_at timestamptz NOT NULL DEFAULT now(); -- of the last event that was stored

-- +goose Down
ALTER TABLE agent_runs DROP COLUMN progress_at;
ALTER TABLE runs
    DROP CONSTRAINT admitted_has_deadline,
    DROP COLUMN admitted_at,
    DROP COLUMN deadline,
    DROP COLUMN step_limit,
    DROP COLUMN try_seconds,
    DROP COLUMN quiet_seconds;
ALTER TABLE repositories
    DROP CONSTRAINT pause_has_reason,
    DROP COLUMN paused_at,
    DROP COLUMN paused_reason,
    DROP COLUMN failures_count_from;
DROP TABLE run_controls;
