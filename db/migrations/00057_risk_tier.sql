-- The risk tier of a change (TASK-21.13, ADR-0039).

-- +goose Up
ALTER TABLE runs ADD COLUMN tier jsonb CONSTRAINT tier_of_a_change CHECK (tier IS NULL OR staging_tree IS NOT NULL);
COMMENT ON COLUMN runs.tier IS 'The risk tier of the change, the rules of the definition that set it and what they read, for exactly the tree that it names. No text of an agent. NULL: a run from before this. Nothing that chooses or judges a gate reads it';
GRANT UPDATE (tier) ON runs TO tada_orchestrator_worker;

-- +goose Down
ALTER TABLE runs DROP COLUMN tier;
