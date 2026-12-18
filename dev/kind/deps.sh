#!/usr/bin/env bash
# Install or update the backing services in the kind cluster and wait until they
# are ready. Safe to repeat; keeps the data.
# Usage: dev/kind/deps.sh   (normally run as: make kind-deps)
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh

cluster_exists || die "there is no cluster; run 'make kind-up' first"

echo "Installing the backing services; the first time downloads their images"
"$HELM" upgrade --install tada-deps ../../deploy/helm/tada-deps \
  --values ../../deploy/helm/values-kind.yaml \
  --kube-context "$CONTEXT" --namespace "$DEPS_NAMESPACE" --create-namespace \
  --wait --wait-for-jobs --timeout 10m >/dev/null || {
  kubectl --namespace "$DEPS_NAMESPACE" get pods >&2
  die "the backing services did not become ready"
}

kubectl --namespace "$DEPS_NAMESPACE" get pods
