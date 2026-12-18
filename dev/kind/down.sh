#!/usr/bin/env bash
# Delete the kind cluster, the registry with its images, and kind's network.
# Usage: dev/kind/down.sh   (normally run as: make kind-down)
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh

"$KIND" delete cluster --name "$CLUSTER"
if docker container inspect "$REGISTRY" >/dev/null 2>&1; then
  docker rm --force --volumes "$REGISTRY" >/dev/null
  echo "Deleted registry $REGISTRY"
fi
# All kind clusters share this network, so keep it while another one exists.
if [ -z "$("$KIND" get clusters --quiet)" ] && docker network inspect kind >/dev/null 2>&1; then
  docker network rm kind >/dev/null
fi
