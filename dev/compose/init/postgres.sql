-- Runs once, when the Postgres volume is empty. After a change here, run
-- `make dev-reset` and `make dev-up`.
--
-- The database tada and the administrator, also tada, come from the POSTGRES_*
-- variables in compose.yaml. roles.sh makes the roles of the services, at every
-- start.
-- Passwords are for local development only.

CREATE ROLE temporal LOGIN PASSWORD 'temporal';
CREATE DATABASE temporal OWNER temporal;
CREATE DATABASE temporal_visibility OWNER temporal;

CREATE ROLE forgejo LOGIN PASSWORD 'forgejo';
CREATE DATABASE forgejo OWNER forgejo;

CREATE ROLE github_standin LOGIN PASSWORD 'github_standin';
CREATE DATABASE github_standin OWNER github_standin;
