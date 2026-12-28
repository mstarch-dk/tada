# Start and stop the cluster with its data; source it after lib.sh. An idle
# cluster takes more than half a core, so it runs only while somebody needs it.
# shellcheck shell=bash

# Whoever uses the cluster in a suite shares this lock, over all worktrees, and
# only who has it alone may stop the cluster.
POWER_LOCK=$HOME/.cache/tada/kind-power.lock
# Exists while the cluster runs only because a suite started it.
WOKEN=$HOME/.cache/tada/kind-woken
mkdir -p "$HOME/.cache/tada"

# start_cluster : start what is stopped, and wait until it works. Fails with
# status 3 if everything ran already. Its callers look at the status, which turns
# `set -e` off in here, so each step says itself when it fails.
start_cluster() {
  local container nodes stopped=''
  nodes=$("$KIND" get nodes --name "$CLUSTER") || die "kind cannot list the nodes of $CLUSTER"
  for container in $nodes; do
    [[ $(docker container inspect --format '{{.State.Running}}' "$container") == true ]] || stopped=yes
  done
  # The registries do not come back by themselves after a restart of the machine.
  for container in $nodes "$REGISTRY" "$SNAPSHOTS" "$SNAPSHOTS_STORE"; do
    docker container inspect "$container" >/dev/null 2>&1 || continue
    docker start "$container" >/dev/null || die "cannot start $container"
  done
  [[ -n $stopped ]] || return 3
  echo "Started the cluster $CLUSTER; waiting until it is ready"
  wait_cluster
}

wait_cluster() {
  local until=$((SECONDS + 240)) pod waiting
  until kubectl get --raw /readyz >/dev/null 2>&1; do
    ((SECONDS < until)) || die "the cluster does not answer; run 'make kind-down' and 'make kind-up'"
    sleep 1
  done
  # The API still has the states from before the stop. A command in a pod of
  # each node works only once that node does.
  for pod in $(kubectl --namespace kube-system get pods --selector k8s-app=cilium --output name); do
    until kubectl --namespace kube-system exec "$pod" --container cilium-agent -- cilium status --brief >/dev/null 2>&1; do
      ((SECONDS < until)) || die "Cilium is not healthy in $pod"
      sleep 1
    done
  done
  kubectl wait --for=condition=Ready nodes --all --timeout=120s >/dev/null || die "the nodes are not ready"
  until waiting=$(not_restarted) && [[ -z $waiting ]]; do
    ((SECONDS < until)) || die "not ready after the start of the cluster: ${waiting//$'\n'/ }"
    sleep 1
  done
}

# not_restarted : the pods of services that are not ready since the start of
# their cluster. "Ready" alone can still be from before the stop.
not_restarted() {
  local since namespace
  since=$(docker container inspect --format '{{.State.StartedAt}}' "$CLUSTER-control-plane") || return
  for namespace in kube-system "$DEPS_NAMESPACE"; do
    kubectl --namespace "$namespace" get pods --output 'jsonpath={range .items[*]}{.metadata.ownerReferences[0].kind} {.metadata.name}{range .status.containerStatuses[*]} {.ready}={.state.running.startedAt}{end}{"\n"}{end}' || return
  done | awk -v since="${since:0:19}" '
    $1 != "ReplicaSet" && $1 != "StatefulSet" { next } # a job, or a part of the cluster itself
    { ok = NF > 2; for (i = 3; i <= NF; i++) if ($i !~ /^true=/ || substr($i, 6, 19) < since) ok = 0 }
    !ok { print $2 }'
}

stop_cluster() {
  rm -f "$WOKEN"
  # shellcheck disable=SC2046 # one word for each node
  docker stop $("$KIND" get nodes --name "$CLUSTER") >/dev/null
}

# use_cluster : for a command of a person, after which the cluster stays on
use_cluster() {
  cluster_exists || die "there is no cluster; run 'make kind-up' first"
  [[ -z ${TADA_KIND_AWAKE-} ]] || return 0 # awake.sh has started it
  local power status=0
  exec {power}>>"$POWER_LOCK"
  flock --shared --timeout 300 "$power" || die "somebody still stops the cluster after 5 minutes"
  rm -f "$WOKEN"
  start_cluster || status=$?
  exec {power}>&-
  [[ $status == 0 || $status == 3 ]] || exit "$status"
}
