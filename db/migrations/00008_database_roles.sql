-- What the roles of tada may do (TASK-5). The administrator has created them with
-- deploy/helm/tada-deps/charts/postgres/files/roles.sh; without that, this fails.
--
-- A new table needs nothing: tada_service may read and write it by default. A
-- new table with evidence needs REVOKE UPDATE, DELETE in its own migration, and
-- a line in appendOnly in dev/schema/rights_test.go.

-- +goose Up
GRANT USAGE ON SCHEMA public TO tada_service, tada_audit;

GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO tada_service;
ALTER DEFAULT PRIVILEGES FOR ROLE tada_migrator IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO tada_service;
REVOKE ALL ON goose_db_version FROM tada_service;

-- What somebody relies on after an incident can only be added to.
REVOKE UPDATE, DELETE ON events, approvals, gate_results, run_manifests FROM tada_service;

-- The database gives an event its number and time, so it cannot be dated back.
REVOKE INSERT ON events FROM tada_service;
GRANT INSERT (type, service, person_id, repository_id, work_item_id, run_id, data) ON events TO tada_service;

-- For audit-copier. MAINTAIN only for LOCK TABLE: it changes no rows.
GRANT SELECT, MAINTAIN ON events TO tada_audit;
GRANT SELECT ON SEQUENCE events_id_seq TO tada_audit;

COMMENT ON TABLE events IS 'The audit log. Services can only add to it, and audit-copier copies it to write-once storage';

-- +goose Down
COMMENT ON TABLE events IS 'The audit log. Only appended to; TASK-5 makes the database enforce that';
ALTER DEFAULT PRIVILEGES FOR ROLE tada_migrator IN SCHEMA public
    REVOKE SELECT, INSERT, UPDATE, DELETE ON TABLES FROM tada_service;
REVOKE ALL ON SEQUENCE events_id_seq FROM tada_audit;
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM tada_service, tada_audit;
REVOKE USAGE ON SCHEMA public FROM tada_service, tada_audit;
