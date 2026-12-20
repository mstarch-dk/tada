#!/bin/bash
# Creates what only an administrator may: the extension vector and the roles of
# tada, of which none is a superuser. docs/environments.md says what each may do;
# the rights on tables are in db/migrations. Closes every other database of this
# server to them. Run it before the first migration and after a new database.
# Safe to repeat, also on a database that was migrated as the administrator: its
# tables get their new owner and keep their rows.
#
# Connects like psql, to the database of tada, as a superuser. Passwords:
# TADA_MIGRATOR_PASSWORD, TADA_SERVICE_PASSWORD and TADA_AUDIT_PASSWORD.
set -euo pipefail

until pg_isready --quiet; do sleep 0.2; done

# psql reads the passwords from the environment, to keep them out of the process list.
psql --no-psqlrc --quiet --set ON_ERROR_STOP=1 <<'SQL'
SET client_min_messages = warning;
\getenv migrator TADA_MIGRATOR_PASSWORD
\getenv service TADA_SERVICE_PASSWORD
\getenv audit TADA_AUDIT_PASSWORD

BEGIN;
SELECT format('CREATE ROLE %I', name) FROM unnest(ARRAY['tada_migrator', 'tada_service', 'tada_audit']) AS name
  WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = name) \gexec
ALTER ROLE tada_migrator LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD :'migrator';
ALTER ROLE tada_service LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD :'service';
ALTER ROLE tada_audit LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD :'audit';

-- Without this, every role may connect to every database. Owners still may.
SELECT format('REVOKE ALL ON DATABASE %I FROM PUBLIC', datname) FROM pg_database WHERE datallowconn \gexec
ALTER DATABASE :"DBNAME" OWNER TO tada_migrator;
GRANT CONNECT ON DATABASE :"DBNAME" TO tada_service, tada_audit;

CREATE EXTENSION IF NOT EXISTS vector;

-- Tables from before these roles, or of a branch that does not know them yet.
SELECT format('ALTER TABLE %s OWNER TO tada_migrator', c.oid::regclass) FROM pg_class c
  WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p', 'v', 'm')
    AND c.relowner <> 'tada_migrator'::regrole
    AND NOT EXISTS (SELECT FROM pg_depend d WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid AND d.deptype = 'e') \gexec
-- The same for a table that such a branch creates later. Those of tada_migrator
-- have this from the migrations.
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO tada_service;
COMMIT;
SQL
echo "the roles of tada"
