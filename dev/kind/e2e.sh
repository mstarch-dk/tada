#!/usr/bin/env bash
# Run the end-to-end test and the test of the protected paths against the services in the kind cluster.
# TESTS=no or PROTECTED_PATHS=no leaves out that part.
# Usage: dev/kind/e2e.sh   (normally run as: make kind-e2e)
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh
source ./forward.sh

api=$(forward api 8080)
gateway=$(forward model-gateway 8080)
postgres=$(forward postgres 5432)
minio=$(forward minio 9000)
temporal=$(forward temporal 7233)
forgejo=$(forward forgejo 3000)
standin=$(forward github-standin 3000)

if [[ ${TESTS:-} != no ]]; then
  # The image in the cluster has the development login, so it must not pass.
  if found=$(../../deploy/release-check.sh tada:kind 2>&1) || [[ $found != *devauth* ]]; then
    die "the release check does not notice the development login: $found"
  fi
  ./snapshots.sh
  # Another namespace for sandboxes, because in its own the worker removes those
  # that it does not know.
  sandboxes=sbx-e2e-$$
  access=$(mktemp -d)
  # intervals <clean-up> <others> : how often the services look for something;
  # empty is as in production
  intervals() {
    "$HELM" upgrade tada ../../deploy/helm/tada --reuse-values --set "orchestratorWorker.cleanUpInterval=$1" \
      --set "mcpGateway.lookInterval=$2" --set "integrations.interval=$2" \
      --kube-context "$CONTEXT" --namespace "$DEPS_NAMESPACE" --wait --timeout 5m >/dev/null
  }
  remove_sandboxes() {
    intervals '' '' || echo "$0: the short intervals are still on; make kind-app sets them back" >&2
    # What TestFlow leaves behind when it is killed: it cuts the stack off from outside.
    kubectl --namespace "$DEPS_NAMESPACE" delete ciliumnetworkpolicy/e2e-no-outside pod/e2e-outside-probe --ignore-not-found --wait=false >/dev/null || true
    "$HELM" uninstall "$sandboxes" --kube-context "$CONTEXT" --namespace "$DEPS_NAMESPACE" >/dev/null || true
    rm -rf "$access"
    stop_forwards
  }
  trap remove_sandboxes EXIT
  intervals 2s 5s # so that the tests do not wait
  "$HELM" install "$sandboxes" ../../deploy/helm/tada-sandboxes --values ../../deploy/helm/values-kind.yaml --set "namespace=$sandboxes" \
    --kube-context "$CONTEXT" --namespace "$DEPS_NAMESPACE" >/dev/null
  worker_access "$DEPS_NAMESPACE" "$access"
  SANDBOX_IMAGE=$(kubectl --namespace "$DEPS_NAMESPACE" get deployment api --output 'jsonpath={.spec.template.spec.containers[0].image}')
  SANDBOX_IMAGE=$SANDBOX_IMAGE SANDBOX_NAMESPACE=$DEPS_NAMESPACE-sandboxes SANDBOX_TEST_NAMESPACE=$sandboxes \
    KUBECTL_COMMAND="$KUBECTL --context $CONTEXT --namespace $DEPS_NAMESPACE" \
    SNAPSHOT_REGISTRY=http://localhost:$SNAPSHOTS_PORT SNAPSHOT_REPOSITORY=localhost:$SNAPSHOTS_PORT/tada-environment SNAPSHOT_ADDRESS=$(snapshots_address) \
    API_URL=http://localhost:$api MODEL_GATEWAY_URL=http://localhost:$gateway S3_ENDPOINT=http://localhost:$minio FORGEJO_URL=http://localhost:$forgejo \
    GITHUB_STANDIN_URL=http://localhost:$standin POSTGRES=localhost:$postgres SERVICE_LOGS='' \
    ON_SERVER="$KUBECTL --context $CONTEXT --namespace $DEPS_NAMESPACE exec deployment/orchestrator-worker -- orchestrator-worker" \
    IN_SERVICE="$KUBECTL --context $CONTEXT --namespace $DEPS_NAMESPACE exec deployment/SERVICE --" \
    GATEWAY_KEYS="$KUBECTL --context $CONTEXT --namespace $DEPS_NAMESPACE get secret model-provider-keys --ignore-not-found --output name" \
    TEMPORAL_ADDRESS=localhost:$temporal FORGEJO_ENV_FILE=$FORGEJO_ENV_FILE DEX_URL='' GRAFANA_URL='' SANDBOX_NETWORK='' ../e2e/run.sh
fi

if [[ ${PROTECTED_PATHS:-} != no ]]; then
  SEED_FORGEJO_URL=http://localhost:$forgejo SEED_GITHUB_STANDIN_URL=http://localhost:$standin \
    SEED_ENV_FILE=$PWD/../../$FORGEJO_ENV_FILE ../seed/protected-paths-test.sh
fi
