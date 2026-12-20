#!/usr/bin/env bash
# Build the snapshots of environments with the agent in them, for the sandboxes
# of this machine. Docker keeps what did not change, so it is quick when repeated.
# Usage: dev/environment/snapshot.sh <name>...   (normally run as: make dev-snapshot)
# SANDBOX_NETWORK is the network with the package mirror, by default that of the
# local stack. Prints the images.
set -euo pipefail
cd "$(dirname "$0")/../.."

SANDBOX_IMAGE=${SANDBOX_IMAGE:-$(docker build --quiet --file deploy/Dockerfile .)}
export SANDBOX_IMAGE SANDBOX_NETWORK=${SANDBOX_NETWORK:-tada_default} SANDBOX_RUNTIME=${SANDBOX_RUNTIME:-runc}
export SANDBOX_NAMESPACE=${SNAPSHOT_NAMESPACE:-env-builder}
docker build --quiet --file images/agent/Dockerfile --tag tada-agent:dev . >/dev/null
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
dev/fixtures/build.sh "$work" >/dev/null
for name in "$@"; do
  go run ./cmd/env-builder build -agent tada-agent:dev -fixtures "$work" "$name"
done
