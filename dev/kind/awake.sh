#!/usr/bin/env bash
# Run a suite while the cluster is on. If the cluster was stopped, start it, and
# stop it again after the suite, also when that fails, unless another suite uses
# it or a person has started it in between.
# Usage: dev/kind/awake.sh <command...>   (the make targets do this)
set -euo pipefail
source "$(dirname "$0")/lib.sh"
source "$(dirname "$0")/power.sh"

[[ -z ${TADA_KIND_AWAKE-} ]] || exec "$@"
cluster_exists || die "there is no cluster; run 'make kind-up' first"
exec {power}>>"$POWER_LOCK"
flock --shared --timeout 300 "$power" || die "somebody still stops the cluster after 5 minutes"

back_to_sleep() {
  [[ -e $WOKEN ]] && flock --exclusive --nonblock "$power" || return 0
  echo "Stopping the cluster $CLUSTER again; its data stays"
  stop_cluster || true
}
trap back_to_sleep EXIT

if [[ $(docker container inspect --format '{{.State.Running}}' "$CLUSTER-control-plane") != true ]]; then
  touch "$WOKEN"
fi
status=0
(start_cluster) || status=$?
[[ $status == 0 || $status == 3 ]] || exit "$status"
# The suite does not inherit the lock, so a process it leaves behind does not keep it.
TADA_KIND_AWAKE=1 "$@" {power}>&-
