#!/usr/bin/env bash
# Run a command against an empty, throwaway Postgres, with the same image, roles
# and databases as in compose. The local stack is not touched and does not have
# to run.
# Usage: dev/schema/with-postgres.sh command...
# Sets for the command: what database-urls.sh exports. $DATABASE_URL has the
# rights of a service, so what works there works in production. $SET_UP_ROLES
# runs roles.sh again.
set -euo pipefail
# Takes one of the places for test suites on this machine; a script inside another one shares its place.
[[ " ${TADA_LOCKS-} " == *" suite "* ]] || exec "$(dirname "${BASH_SOURCE[0]}")/../lock.sh" suite "$0" "$@"
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
source dev/schema/database-urls.sh

image=$(sed -n 's/^ *image: *\(pgvector\/[^ ]*\).*/\1/p' dev/compose/compose.yaml)
[[ -n $image ]] || { echo "$0: no pgvector image in dev/compose/compose.yaml" >&2; exit 1; }

container=$(docker run --detach --rm --publish 127.0.0.1::5432 --tmpfs /var/lib/postgresql \
  --env POSTGRES_USER=tada --env POSTGRES_PASSWORD=tada --env POSTGRES_DB=tada \
  --volume "$PWD/dev/compose/init/postgres.sql:/docker-entrypoint-initdb.d/10-databases.sql:ro" \
  --volume "$PWD/deploy/helm/tada-deps/charts/postgres/files/roles.sh:/roles.sh:ro" "$image")
trap 'docker rm --force --volumes "$container" >/dev/null' EXIT

# Over TCP, because the init phase only listens on the Unix socket.
for ((i = 0; ; i++)); do
  docker exec "$container" pg_isready --quiet --host 127.0.0.1 --username tada && break
  ((i < 120)) || { docker logs "$container" >&2; echo "$0: Postgres did not start" >&2; exit 1; }
  sleep 0.5
done
export SET_UP_ROLES="docker exec --env PGHOST=127.0.0.1 --env PGUSER=tada --env PGDATABASE=tada --env TADA_MIGRATOR_PASSWORD=tada-migrator --env TADA_SERVICE_PASSWORD=tada-service --env TADA_AUDIT_PASSWORD=tada-audit $container bash /roles.sh"
$SET_UP_ROLES >/dev/null

database_urls "$(docker port "$container" 5432/tcp | head -n 1)"
"$@"
