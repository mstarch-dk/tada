#!/usr/bin/env bash
# Run a command against an empty, throwaway MinIO with the buckets of tada, the
# same image as in compose. $S3_ENDPOINT and $S3_SECRET_KEY are those of the user
# orchestrator-worker. The local stack is not touched.
# Usage: dev/environment/with-minio.sh command...
set -euo pipefail
# Takes one of the places for test suites on this machine; a script inside another one shares its place.
[[ " ${TADA_LOCKS-} " == *" suite "* ]] || exec "$(dirname "${BASH_SOURCE[0]}")/../lock.sh" suite "$0" "$@"
cd "$(dirname "${BASH_SOURCE[0]}")/../.."

image=$(sed -n 's/^ *image: *\(pgsty\/silo:[^ ]*\).*/\1/p' dev/compose/compose.yaml)
[[ -n $image ]] || { echo "$0: no image of minio in dev/compose/compose.yaml" >&2; exit 1; }

container=$(docker run --detach --rm --publish 127.0.0.1::9000 --tmpfs /data \
  --env MINIO_ROOT_USER=tada --env MINIO_ROOT_PASSWORD=tada-minio --env MC_HOST_local=http://tada:tada-minio@127.0.0.1:9000 \
  --env ORCHESTRATOR_WORKER_SECRET_KEY=orchestrator-worker-minio --env API_SECRET_KEY=api-minio --env AUDIT_COPIER_SECRET_KEY=audit-copier-minio \
  --volume "$PWD/deploy/helm/tada-deps/charts/minio/files/buckets.sh:/init.sh:ro" "$image" server /data)
trap 'docker rm --force --volumes "$container" >/dev/null' EXIT
docker exec "$container" sh /init.sh >/dev/null

address=$(docker port "$container" 9000/tcp | head -n 1)
export S3_ENDPOINT="http://$address" S3_SECRET_KEY=orchestrator-worker-minio
"$@"
