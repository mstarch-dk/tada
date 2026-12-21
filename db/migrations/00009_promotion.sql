-- What the promotion to GitHub needs (TASK-12.12). The default rights of
-- 00008_database_roles.sql cover the new columns.

-- +goose Up
ALTER TABLE runs
    -- The change left staging, or will at the next synchronisation, without
    -- being merged: rejected, no longer the tree that was judged, a conflict, or
    -- a pull request that was closed.
    ADD COLUMN withdrawn_at timestamptz,
    ADD COLUMN withdrawn_reason text CHECK (char_length(withdrawn_reason) <= 2000),
    ADD CONSTRAINT withdrawn_has_reason CHECK ((withdrawn_at IS NULL) = (withdrawn_reason IS NULL));

ALTER TABLE promotions ADD COLUMN repository_id uuid REFERENCES repositories;
UPDATE promotions p SET repository_id = w.repository_id
FROM runs r JOIN work_items w ON w.id = r.work_item_id WHERE r.id = p.run_id;
ALTER TABLE promotions ALTER COLUMN repository_id SET NOT NULL;
-- The tree of a second change contains the first one, so nobody tested it alone
-- (ADR-0010).
CREATE UNIQUE INDEX one_promotion_at_a_time ON promotions (repository_id) WHERE status IN ('opening', 'open');

-- +goose Down
ALTER TABLE promotions DROP COLUMN repository_id;
ALTER TABLE runs DROP CONSTRAINT withdrawn_has_reason, DROP COLUMN withdrawn_at, DROP COLUMN withdrawn_reason;
