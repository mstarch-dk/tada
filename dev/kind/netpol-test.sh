#!/usr/bin/env bash
# Prove that the cluster enforces egress policy: from a pod on the sandbox node,
# everything is reachable without a policy, and with default-deny egress only
# the allowed destination is. Without the first half, a cluster with no network
# at all would pass.
# Usage: dev/kind/netpol-test.sh   (normally run as: make kind-test)
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh

NAMESPACE=tada-netpol-test
EXTERNAL=1.1.1.1:443 # an address, so that blocked DNS cannot be the reason for a failure

cluster_exists || die "there is no cluster; run 'make kind-up' first"
cleanup() { kubectl delete namespace "$NAMESPACE" --ignore-not-found --wait="$1" >/dev/null; }
cleanup true
trap 'cleanup false' EXIT

kubectl apply -f netpol-test.yaml >/dev/null
kubectl --namespace "$NAMESPACE" wait --for=condition=Ready pod --all --timeout=180s >/dev/null ||
  die "the test pods did not start: $(kubectl --namespace "$NAMESPACE" get pods)"

pod_address() { kubectl --namespace "$NAMESPACE" get pod "$1" --output 'jsonpath={.status.podIP}:8080'; }
allowed=$(pod_address allowed)
other=$(pod_address other)

failed=0
# expect <open|blocked> <description> <address>
# agnhost prints TIMEOUT when packets are dropped. Any other error, such as
# REFUSED, is not proof of a policy.
expect() {
  local want=$1 what=$2 address=$3 out got
  if out=$(kubectl --namespace "$NAMESPACE" exec client -- /agnhost connect --timeout=3s "$address" 2>&1); then
    got=open
  elif grep -q TIMEOUT <<<"$out"; then
    got=blocked
  else
    got="error: $out"
  fi
  if [ "$got" = "$want" ]; then
    printf 'ok    %-8s %s (%s)\n' "$got" "$what" "$address"
  else
    printf 'FAIL  %s (%s): want %s, got %s\n' "$what" "$address" "$want" "$got"
    failed=1
  fi
}

echo 'Without a policy:'
expect open 'external address' "$EXTERNAL"
expect open 'allowed pod' "$allowed"
expect open 'other pod' "$other"
((failed == 0)) || die "the starting state is wrong, so the policy cannot be tested; is there an internet connection?"

kubectl apply -f netpol-test-policy.yaml >/dev/null
# Cilium applies a policy shortly after the API server accepts it.
for _ in {1..10}; do
  kubectl --namespace "$NAMESPACE" exec client -- /agnhost connect --timeout=1s "$other" >/dev/null 2>&1 || break
  sleep 1
done

echo 'With default-deny egress and one allowed pod:'
expect blocked 'external address' "$EXTERNAL"
expect open 'allowed pod' "$allowed"
expect blocked 'other pod' "$other"
((failed == 0)) || die "the cluster does not enforce the policy"
