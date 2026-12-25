-- Each change stands alone and has its own pull request (TASK-30.2, ADR-0010).
-- runs.staging_commit and staging_tree keep their names: they are now the end of
-- the branch of the run on Forgejo, and its tree.

-- +goose Up
-- The repositories of before have changes on top of each other in staging/main.
-- integrations sets the time once those are merged or rejected.
ALTER TABLE repositories ADD COLUMN side_by_side_at timestamptz DEFAULT now();
UPDATE repositories SET side_by_side_at = NULL WHERE staging_name LIKE '%/%';
COMMENT ON COLUMN repositories.side_by_side_at IS 'Since when each change is made on the main of the product alone. NULL: changes still wait in staging/main, so no run begins and nothing is promoted';

DROP INDEX one_promotion_at_a_time;
CREATE UNIQUE INDEX one_active_promotion_for_each_run ON promotions (run_id) WHERE status IN ('opening', 'open');
CREATE INDEX ON promotions (repository_id) WHERE status IN ('opening', 'open');

-- A made-up model or agent, and a run that only plans, never get to the product.
CREATE FUNCTION can_become_pull(settings jsonb) RETURNS boolean
LANGUAGE sql IMMUTABLE SET search_path = pg_catalog, public, pg_temp AS $$
    SELECT coalesce(settings->>'gateway_mode', 'live') NOT IN ('fake', 'replay')
       AND coalesce(settings->>'executor', '') NOT LIKE 'fake:%'
       AND coalesce(settings->>'pipeline', '') NOT IN ('planner', 'rework')
$$;

CREATE VIEW open_changes AS
SELECT r.id AS run_id, w.repository_id, w.number AS item_number, r.ended_at IS NULL AS works
FROM runs r JOIN work_items w ON w.id = r.work_item_id
WHERE can_become_pull(r.settings) AND (
    r.ended_at IS NULL AND r.admitted_at IS NOT NULL
    OR r.status = 'succeeded' AND r.staging_tree IS NOT NULL AND r.withdrawn_at IS NULL
        AND NOT EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status = 'merged')
    OR EXISTS (SELECT FROM promotions p WHERE p.run_id = r.id AND p.status IN ('opening', 'open')));
COMMENT ON VIEW open_changes IS 'What is a pull request on the product or can become one without a new run: runs that work, changes that wait for a decision, and open pull requests';
REVOKE INSERT, UPDATE, DELETE ON open_changes FROM tada_service;

-- +goose Down
-- Fails while a repository has several open promotions: close them first.
DROP VIEW open_changes;
DROP FUNCTION can_become_pull(jsonb);
DROP INDEX promotions_repository_id_idx;
DROP INDEX one_active_promotion_for_each_run;
CREATE UNIQUE INDEX one_promotion_at_a_time ON promotions (repository_id) WHERE status IN ('opening', 'open');
ALTER TABLE repositories DROP COLUMN side_by_side_at;
