#!/usr/bin/env bash
# Run Tilt against the kind cluster: `up` until interrupted, or `down` to delete
# what it deployed.
# Usage: dev/kind/dev.sh up|down   (normally run as: make kind-dev, make kind-dev-down)
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh

cluster_exists || die "there is no cluster; run 'make kind-up' first"
cd ../..
exec "${TILT:-tilt}" "$1" --context "$CONTEXT"
