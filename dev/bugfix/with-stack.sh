#!/usr/bin/env bash
# Run a command next to everything that a run needs: throwaway Forgejos,
# Postgres, MinIO, Temporal and package mirror, and a snapshot of the fixture
# go-stockroom with the agent in it. The local stack is not touched.
# Usage: dev/bugfix/with-stack.sh <command...>   (normally run as: make bugfix-test)
set -euo pipefail
cd "$(dirname "$0")/../.."

if [[ ${1-} != --inside ]]; then
  [[ -f dev/.temporal-tls/orchestrator-worker/tls.crt ]] || dev/temporal-certs.sh
  # seed.sh reads these names, so they must not come from outside.
  STACK_FILE=dev/bugfix/compose.override.yaml STACK_SERVICES="minio temporal package-mirror" \
    exec dev/staging/with-forgejos.sh "$0" --inside "$@"
fi
shift

# address <service> <port> : where it is on this machine
address() { docker port "$STACK-$1-1" "$2/tcp" | head -n 1; }

docker compose --project-name "$STACK" --file dev/compose/compose.yaml --file dev/staging/compose.override.yaml \
  --file dev/bugfix/compose.override.yaml --profile core run --rm temporal-namespace >/dev/null 2>&1

TEMPORAL_ADDRESS=$(address temporal 7233)
TEMPORAL_CERTIFICATES=$PWD/dev/.temporal-tls
S3_ENDPOINT=http://$(address minio 9000)
export TEMPORAL_ADDRESS TEMPORAL_CERTIFICATES S3_ENDPOINT

SANDBOX_IMAGE=$(docker build --quiet --file deploy/Dockerfile .)
export SANDBOX_IMAGE SANDBOX_NETWORK=${STACK}_default SANDBOX_RUNTIME=${SANDBOX_RUNTIME:-runc}
export SNAPSHOT_NAMESPACE=build-$$
dev/environment/snapshot.sh go-stockroom >/dev/null
"$@"
