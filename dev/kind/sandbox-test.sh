#!/usr/bin/env bash
# Run the contract test of the sandboxes (internal/sandbox) with the Kubernetes
# provider, in namespaces of its own and with the chart tada-sandboxes. The test
# has the token of the worker, so it also shows that its few rights are enough.
# The services in the cluster are not touched.
# HANDLER=runsc runs it under gVisor, as dev/kind/gvisor.sh does; the provider
# then refuses every other kernel. AGENT=1 adds a run of OpenHands with the
# real model-gateway, under dev/schema/with-postgres.sh with the schema.
# Usage: dev/kind/sandbox-test.sh [-run <tests>]   (normally run as: make kind-sandbox-test)
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh

cluster_exists || die "there is no cluster; run 'make kind-up' first"
namespace=sbx-$$
work=$(mktemp -d)
cleanup() {
  kubectl delete namespace "$namespace-sandboxes" --ignore-not-found --wait=false >/dev/null || true
  "$HELM" uninstall sandboxes --kube-context "$CONTEXT" --namespace "$namespace" >/dev/null 2>&1 || true
  kubectl delete namespace "$namespace" --ignore-not-found --wait=false >/dev/null || true
  rm -rf "$work"
}
trap cleanup EXIT

repository=localhost:$REGISTRY_PORT/tada-sandbox-test
docker build --quiet --file ../../deploy/Dockerfile --tag "$repository:latest" ../.. >/dev/null
docker push --quiet "$repository:latest" >/dev/null
SANDBOX_IMAGE=$(docker image inspect --format '{{range .RepoDigests}}{{println .}}{{end}}' "$repository:latest" |
  grep -m 1 "^$repository@sha256:") || die "the registry gave no digest for $repository"

kubectl create namespace "$namespace" >/dev/null
kubectl --namespace "$namespace" create serviceaccount orchestrator-worker >/dev/null
for name in model-gateway forgejo package-mirror postgres; do
  sed "s/NAME/$name/g" sandbox-test.yaml | kubectl --namespace "$namespace" apply -f - >/dev/null
done
kubectl --namespace "$namespace" apply -f - >/dev/null <<'YAML'
# Shows what answers when no policy is in the way.
apiVersion: v1
kind: Pod
metadata: {name: outsider, labels: {app: outsider}}
spec:
  nodeSelector: {tada/pool: sandbox}
  tolerations: [{key: tada/pool, operator: Equal, value: sandbox, effect: NoSchedule}]
  automountServiceAccountToken: false
  enableServiceLinks: false
  terminationGracePeriodSeconds: 0
  containers:
    - name: outsider
      image: alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf
      command: [sleep, infinity]
---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata: {name: from-outsider}
spec:
  podSelector: {matchLabels: {tada/test: sandbox}}
  policyTypes: [Ingress]
  ingress: [{from: [{podSelector: {matchLabels: {app: outsider}}}]}]
YAML
# forgejo has another port here than in the chart, because all stand-ins are equal.
"$HELM" install sandboxes ../../deploy/helm/tada-sandboxes --set handler="${HANDLER:-runc}" --set services.forgejo=8080 \
  --kube-context "$CONTEXT" --namespace "$namespace" >/dev/null
kubectl --namespace "$namespace" wait --for=condition=Ready pod --all --timeout=180s >/dev/null ||
  die "the stand-ins did not start: $(kubectl --namespace "$namespace" get pods)"

if [[ ${AGENT:-} == 1 ]]; then
  # The Postgres of with-postgres.sh, for model-gateway in a pod: on kind's
  # network, which a pod reaches through its node.
  database=$(docker ps --quiet --filter "publish=$(sed 's/.*@[^:]*:\([0-9]*\)\/.*/\1/' <<<"$DATABASE_URL")")
  [[ -n $database ]] || die "AGENT=1 needs dev/schema/with-postgres.sh"
  docker network connect kind "$database"
  # Docker gives the container another port on this machine then.
  source ../schema/database-urls.sh
  database_urls "$(docker port "$database" 5432/tcp | head -n 1)"
  address=$(docker container inspect --format '{{.NetworkSettings.Networks.kind.IPAddress}}' "$database")
  export SANDBOX_TEST_GATEWAY_DATABASE="postgres://tada_model_gateway:tada-model-gateway@$address:5432/tada?sslmode=disable"
  SANDBOX_TEST_REPO=$(../fixtures/build.sh "$work/fixtures" go-stockroom)
  agent=localhost:$REGISTRY_PORT/tada-sandbox-agent
  docker build --quiet --file ../baseline/images/stockroom.Dockerfile --tag "$agent:latest" "$SANDBOX_TEST_REPO" >/dev/null
  docker push --quiet "$agent:latest" >/dev/null
  SANDBOX_TEST_AGENT_IMAGE=$(docker image inspect --format '{{range .RepoDigests}}{{println .}}{{end}}' "$agent:latest" |
    grep -m 1 "^$agent@sha256:") || die "the registry gave no digest for $agent"
  export SANDBOX_TEST_REPO SANDBOX_TEST_AGENT_IMAGE
fi

worker_access "$namespace" "$work"
export SANDBOX_IMAGE SANDBOX_TEST_NAMESPACE=$namespace SANDBOX_TEST_HANDLER=${HANDLER:-runc} KUBECTL_COMMAND="$KUBECTL --context $CONTEXT"
cd ../..
"${GO:-go}" test -tags kubernetes -count 1 -timeout 30m -v ./internal/sandbox/kubernetes "$@"
