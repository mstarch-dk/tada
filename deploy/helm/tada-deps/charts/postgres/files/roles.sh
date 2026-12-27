#!/bin/bash
# Creates what only an administrator may: the extension vector and the roles of
# tada, of which none is a superuser. docs/environments.md says what each may do;
# the rights on tables are in db/migrations. Closes every other database of this
# server to them. Run it before the first migration and after a new database.
# Safe to repeat, also on a database that was migrated as the administrator: its
# tables get their new owner and keep their rows.
#
# Connects like psql, to the database of tada, as a superuser. The password of
# each role is in a variable, such as TADA_MODEL_GATEWAY_PASSWORD for
# tada_model_gateway. A role without one exists, but cannot log in.
#
# tada_service is what all services shared before 2026-12-27. Only a local stack
# gives it a password: tests, and branches from before, then use it with the
# rights of all services together.
set -euo pipefail

: "${TADA_MIGRATOR_PASSWORD:?}"
until pg_isready --quiet; do sleep 0.2; done

services="tada_api tada_orchestrator_worker tada_model_gateway tada_mcp_gateway tada_backlog_tools tada_integrations"

# psql reads the passwords from the environment, to keep them out of the process list.
{
  cat <<'SQL'
SET client_min_messages = warning;
BEGIN;
SQL
  for role in tada_migrator tada_audit $services tada_service; do
    cat <<SQL
\\set role $role
\\set password ''
\\getenv password ${role^^}_PASSWORD
SQL
    cat <<'SQL'
SELECT format('CREATE ROLE %I', :'role') WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = :'role') \gexec
SELECT :'password' <> '' AS can_log_in \gset
ALTER ROLE :"role" NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
\if :can_log_in
ALTER ROLE :"role" LOGIN PASSWORD :'password';
\else
ALTER ROLE :"role" NOLOGIN PASSWORD NULL;
\endif
SQL
  done
  # Still about tada_service, the last one.
  cat <<SQL
\\if :can_log_in
GRANT ${services// /, } TO tada_service;
\\else
REVOKE ${services// /, } FROM tada_service;
\\endif
SQL
  cat <<SQL
-- Without this, every role may connect to every database. Owners still may.
SELECT format('REVOKE ALL ON DATABASE %I FROM PUBLIC', datname) FROM pg_database WHERE datallowconn \\gexec
ALTER DATABASE :"DBNAME" OWNER TO tada_migrator;
GRANT CONNECT ON DATABASE :"DBNAME" TO tada_audit, tada_service, ${services// /, };
SQL
  cat <<'SQL'
CREATE EXTENSION IF NOT EXISTS vector;

-- Tables from before these roles, or of a branch that does not know them yet.
SELECT format('ALTER TABLE %s OWNER TO tada_migrator', c.oid::regclass) FROM pg_class c
  WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p', 'v', 'm')
    AND c.relowner <> 'tada_migrator'::regrole
    AND NOT EXISTS (SELECT FROM pg_depend d WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid AND d.deptype = 'e') \gexec
-- An earlier version gave tada_service rights on new tables of the administrator.
ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON TABLES FROM tada_service;
COMMIT;
SQL
} | psql --no-psqlrc --quiet --set ON_ERROR_STOP=1
echo "the roles of tada"
