#!/usr/bin/env bash
# Delete the kind cluster, the registries with their images, and kind's network.
# Usage: dev/kind/down.sh   (normally run as: make kind-down)
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh
source ./power.sh

"$KIND" delete cluster --name "$CLUSTER"
rm -f "$WOKEN"
for registry in "$REGISTRY" "$SNAPSHOTS_STORE" "$SNAPSHOTS"; do
  if docker container inspect "$registry" >/dev/null 2>&1; then
    docker rm --force --volumes "$registry" >/dev/null
    echo "Deleted registry $registry"
  fi
done
# All kind clusters share this network, so keep it while another one exists.
if [ -z "$("$KIND" get clusters --quiet)" ] && docker network inspect kind >/dev/null 2>&1; then
  docker network rm kind >/dev/null
fi
