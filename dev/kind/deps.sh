#!/usr/bin/env bash
# Install or update the backing services in the kind cluster and wait until they
# are ready. Safe to repeat; keeps the data.
# Usage: dev/kind/deps.sh   (normally run as: make kind-deps)
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh

cluster_exists || die "there is no cluster; run 'make kind-up' first"
# Also for a cluster that is older than this registry.
./snapshots-registry.sh

kubectl create namespace "$DEPS_NAMESPACE" --dry-run=client --output yaml | kubectl apply -f - >/dev/null
../temporal-certs.sh
kubectl --namespace "$DEPS_NAMESPACE" delete secret temporal-certificate-api --ignore-not-found >/dev/null # of before ADR-0049
for dir in ../.temporal-tls/*/; do
  kubectl --namespace "$DEPS_NAMESPACE" create secret generic "temporal-certificate-$(basename "$dir")" \
    --dry-run=client --output yaml --from-file="$dir" |
    kubectl label --local --filename - --output yaml tada/certificate=temporal |
    kubectl --namespace "$DEPS_NAMESPACE" apply -f - >/dev/null
done

echo "Installing the backing services; the first time downloads their images"
"$HELM" upgrade --install tada-deps ../../deploy/helm/tada-deps \
  --values ../../deploy/helm/values-kind.yaml \
  --set-string "temporal.certificatesVersion=$(certificates_version)" \
  --set-string "network.registries.images.address=$(registry_address)" \
  --set-string "network.registries.snapshots.address=$(snapshots_address)" \
  --kube-context "$CONTEXT" --namespace "$DEPS_NAMESPACE" \
  --wait --wait-for-jobs --timeout 10m >/dev/null || {
  kubectl --namespace "$DEPS_NAMESPACE" get pods >&2
  die "the backing services did not become ready"
}

kubectl --namespace "$DEPS_NAMESPACE" get pods
