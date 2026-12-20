#!/usr/bin/env bash
# Run a command against an empty, throwaway Postgres, the same image as in
# compose. The local stack is not touched and does not have to run.
# Usage: dev/schema/with-postgres.sh command...   (DATABASE_URL is set for it)
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."

image=$(sed -n 's/^ *image: *\(pgvector\/[^ ]*\).*/\1/p' dev/compose/compose.yaml)
[[ -n $image ]] || { echo "$0: no pgvector image in dev/compose/compose.yaml" >&2; exit 1; }

container=$(docker run --detach --rm --publish 127.0.0.1::5432 --tmpfs /var/lib/postgresql \
  --env POSTGRES_USER=tada --env POSTGRES_PASSWORD=tada --env POSTGRES_DB=tada "$image")
trap 'docker rm --force --volumes "$container" >/dev/null' EXIT

# Over TCP, because the init phase only listens on the Unix socket.
for ((i = 0; ; i++)); do
  docker exec "$container" pg_isready --quiet --host 127.0.0.1 --username tada && break
  ((i < 120)) || { docker logs "$container" >&2; echo "$0: Postgres did not start" >&2; exit 1; }
  sleep 0.5
done

address=$(docker port "$container" 5432/tcp | head -n 1)
export DATABASE_URL="postgres://tada:tada@$address/tada?sslmode=disable"
"$@"
