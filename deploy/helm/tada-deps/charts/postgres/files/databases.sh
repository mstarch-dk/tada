#!/bin/bash
# Creates the roles and databases in $DATABASES, "database:owner" separated by
# spaces, and sets the passwords of the roles from /credentials/<role>. Safe to
# repeat.
set -euo pipefail

until pg_isready --quiet; do
  echo "waiting for $PGHOST"
  sleep 1
done

for entry in $DATABASES; do
  database=${entry%%:*}
  owner=${entry#*:}
  password=$(cat "/credentials/$owner")
  # psql reads the password from the environment, to keep it out of the process list.
  PASSWORD=$password psql --no-psqlrc --quiet --set ON_ERROR_STOP=1 \
    --set "database=$database" --set "owner=$owner" <<'SQL'
\getenv password PASSWORD
SELECT format('CREATE ROLE %I LOGIN', :'owner')
  WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = :'owner') \gexec
ALTER ROLE :"owner" PASSWORD :'password';
SELECT format('CREATE DATABASE %I OWNER %I', :'database', :'owner')
  WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = :'database') \gexec
SQL
  echo "database $database, owner $owner"
done
