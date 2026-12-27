#!/usr/bin/env bash
# Stop the kind cluster and keep its data. The registries stay on: they need
# next to nothing, and the cluster of kind-gvisor-test uses one of them.
# Usage: dev/kind/stop.sh   (normally run as: make kind-stop)
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh
source ./power.sh

cluster_exists || die "there is no cluster"
exec {power}>>"$POWER_LOCK"
flock --exclusive --nonblock "$power" || die "a suite uses the cluster; try again when it has ended"
stop_cluster
echo "Stopped the cluster $CLUSTER. The kind targets of make start it again when they need it"
