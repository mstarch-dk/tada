#!/usr/bin/env bash
# Build the snapshots of environments, with the agent in them, and put them in
# the registry of the cluster, where orchestrator-worker looks for them by tag.
# A throwaway package mirror serves the build; the local stack is not touched.
# Usage: dev/kind/snapshots.sh <name>...   (normally run as: make kind-snapshots)
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh
cd ../..

echo "Building the snapshots; the first time takes some minutes"
for name in "$@"; do
  snapshot=$(dev/environment/with-mirror.sh dev/environment/snapshot.sh "$name" | tail -n 1)
  echo "Pushed $(push "$snapshot" "tada-environment:$name")"
done
