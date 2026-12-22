-- The branches of deleted runs in staging (TASK-18, ADR-0029).

-- +goose Up
-- Which of these runs are deleted: the audit log says so, and the run has no
-- row. orchestrator-worker deletes the branch of a run only then, so an empty
-- or wrong database deletes nothing. Services cannot read the audit log, so
-- this has the rights of its owner and gives out only the ids that it was given.
-- +goose StatementBegin
CREATE FUNCTION deleted_runs(candidates uuid[]) RETURNS SETOF uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public, pg_temp AS $$
    SELECT DISTINCT e.run_id FROM events e
    WHERE e.type = 'run.deleted' AND e.run_id = ANY (candidates)
      AND NOT EXISTS (SELECT FROM runs r WHERE r.id = e.run_id)
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION deleted_runs(uuid[]) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION deleted_runs(uuid[]) TO tada_service;

-- +goose Down
DROP FUNCTION deleted_runs(uuid[]);
