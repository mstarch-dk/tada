#!/usr/bin/env bash
# Install or update tada's own services in the kind cluster: update the backing
# services, whose chart has the network policies, seed the Forgejos, migrate the
# database, build and push the image, install the chart. Safe to repeat.
# Usage: dev/kind/app.sh   (normally run as: make kind-app)
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh
source ./forward.sh
cd ../..

dev/kind/deps.sh

forgejo=$(forward forgejo 3000)
standin=$(forward github-standin 3000)
postgres=$(forward postgres 5432)

SEED_FORGEJO_URL=http://localhost:$forgejo SEED_GITHUB_STANDIN_URL=http://localhost:$standin \
  SEED_ENV_FILE=$PWD/$FORGEJO_ENV_FILE SEED_EXEC=$PWD/dev/kind/exec.sh dev/seed/seed.sh

GOOSE_DRIVER=postgres GOOSE_MIGRATION_DIR=db/migrations \
  GOOSE_DBSTRING="postgres://tada_migrator:tada-migrator@localhost:$postgres/tada?sslmode=disable" "${GOOSE:-goose}" up
SEED_EXEC=$PWD/dev/kind/exec.sh dev/seed/repositories.sh

dev/run-token-keys.sh
# secret <name> <key> <file>
secret() {
  kubectl --namespace "$DEPS_NAMESPACE" create secret generic "$1" --dry-run=client --output yaml --from-file="$2=$3" |
    kubectl --namespace "$DEPS_NAMESPACE" apply -f - >/dev/null
}
# Tokens go through a file descriptor, where other processes cannot see them.
secret forgejo-bot token <(sed -n 's/^FORGEJO_BOT_TOKEN=//p' "$FORGEJO_ENV_FILE" | tr -d '\n')
secret forgejo-run-admin token <(sed -n 's/^FORGEJO_RUN_ADMIN_TOKEN=//p' "$FORGEJO_ENV_FILE" | tr -d '\n')
secret github-standin-bot token <(sed -n 's/^GITHUB_STANDIN_BOT_TOKEN=//p' "$FORGEJO_ENV_FILE" | tr -d '\n')
secret run-token-signing-key private.pem dev/.run-token/private.pem
# The only login that may write snapshots, for env-builder alone.
kubectl --namespace "$DEPS_NAMESPACE" create secret generic snapshot-writer --dry-run=client --output yaml \
  --from-literal=user="$SNAPSHOTS_WRITER" --from-file=password=<(snapshots_password "$SNAPSHOTS_WRITER" | tr -d '\n') |
  kubectl --namespace "$DEPS_NAMESPACE" apply -f - >/dev/null
snapshot_reader "$DEPS_NAMESPACE" # for the worker
# Pods read the tokens only when they start, so a new token must give a new pod.
token_version=$(kubectl --namespace "$DEPS_NAMESPACE" get secret forgejo-bot forgejo-run-admin github-standin-bot \
  --output jsonpath='{.items[*].metadata.resourceVersion}')
kubectl --namespace "$DEPS_NAMESPACE" create configmap run-token-keys --dry-run=client --output yaml \
  --from-file=public.pem=dev/.run-token/public.pem |
  kubectl --namespace "$DEPS_NAMESPACE" apply -f - >/dev/null

kubectl --namespace "$DEPS_NAMESPACE" create configmap definition-signers --dry-run=client --output yaml \
  --from-file=dev/.definitions/signers |
  kubectl --namespace "$DEPS_NAMESPACE" apply -f - >/dev/null
definitions_version=$(kubectl --namespace "$DEPS_NAMESPACE" get configmap definition-signers --output jsonpath='{.metadata.resourceVersion}')
kubectl --namespace "$DEPS_NAMESPACE" create configmap agentgateway --dry-run=client --output yaml \
  --from-file=deploy/agentgateway/config.yaml |
  kubectl --namespace "$DEPS_NAMESPACE" apply -f - >/dev/null
kubectl --namespace "$DEPS_NAMESPACE" create secret generic mcp-keys --dry-run=client --output yaml --from-file=dev/.mcp-keys |
  kubectl --namespace "$DEPS_NAMESPACE" apply -f - >/dev/null
kubectl --namespace "$DEPS_NAMESPACE" create configmap fake-scripts --dry-run=client --output yaml --from-file=dev/fakes/model |
  kubectl --namespace "$DEPS_NAMESPACE" apply -f - >/dev/null
# The mirror of compose, with the DNS server of the cluster.
resolver=kube-dns.kube-system.svc.cluster.local
kubectl --namespace "$DEPS_NAMESPACE" create configmap package-mirror --dry-run=client --output yaml \
  --from-file=nginx.conf=<(sed "s/resolver 127\.0\.0\.11 /resolver $resolver /" deploy/package-mirror/nginx.conf) \
  --from-file=deploy/package-mirror/go-hosts.conf |
  kubectl --namespace "$DEPS_NAMESPACE" apply -f - >/dev/null
mirror_version=$(kubectl --namespace "$DEPS_NAMESPACE" get configmap package-mirror --output jsonpath='{.metadata.resourceVersion}')
# A running pod sees a changed ConfigMap only after up to a minute, and every
# worktree has its own key, so a change must give a new pod.
config_version=$(kubectl --namespace "$DEPS_NAMESPACE" get configmap run-token-keys fake-scripts \
  --output jsonpath='{range .items[*]}{.metadata.resourceVersion}-{end}')

mcp_version=$(kubectl --namespace "$DEPS_NAMESPACE" get configmap/agentgateway configmap/run-token-keys secret/mcp-keys \
  --output jsonpath='{range .items[*]}{.metadata.resourceVersion}-{end}')

echo "Building the image"
docker build --quiet --file deploy/Dockerfile --build-arg TAGS=devauth --tag tada:kind . >/dev/null
docker build --quiet --file deploy/Dockerfile --build-arg TAGS=devauth --target worker --tag tada-worker:kind . >/dev/null
# By digest: the chart demands it, and a changed image gives new pods while an
# equal one does not.
image=$(push tada:kind tada:kind)
docker build --quiet --tag tada-mcp-fixture:kind dev/fakes/mcp >/dev/null
fixture_image=$(push tada-mcp-fixture:kind tada-mcp-fixture:kind)
worker_image=$(push tada-worker:kind tada-worker:kind)
# What env-builder makes snapshots from: the toolchains of its repositories,
# with the tag that internal/environment computes, and the agent alone.
for name in $(sed -n 's/^  repositories: \[\(.*\)\]$/\1/p' deploy/helm/values-kind.yaml | tr ',' ' '); do
  sed -n 's/^toolchain: *\([a-z0-9-]*\).*/\1/p' "definitions/environments/$name.yaml"
done | sort -u | while read -r toolchain; do
  tag=tada-toolchain:$toolchain-$(sha256sum "images/$toolchain.Dockerfile" | cut -c1-12)
  docker build --quiet --provenance=false --tag "$tag" - <"images/$toolchain.Dockerfile" >/dev/null
  push "$tag" "$tag" >/dev/null
done
docker build --quiet --file images/agent/Dockerfile --target layer --tag tada-agent-layer:kind . >/dev/null
agent_layer=$(push tada-agent-layer:kind tada-agent-layer:kind)

# The namespace of the sandboxes, with the rights of the worker there.
"$HELM" upgrade --install tada-sandboxes deploy/helm/tada-sandboxes --values deploy/helm/values-kind.yaml \
  --set "namespace=$DEPS_NAMESPACE-sandboxes" --kube-context "$CONTEXT" --namespace "$DEPS_NAMESPACE" >/dev/null
snapshot_reader "$DEPS_NAMESPACE-sandboxes" # for the nodes
# And that of the builds of snapshots, which reach only the package mirror.
"$HELM" upgrade --install tada-builds deploy/helm/tada-sandboxes --values deploy/helm/values-kind.yaml \
  --set "namespace=$DEPS_NAMESPACE-builds" --set worker=env-builder \
  --set services.model-gateway=null --set services.forgejo=null --set services.agentgateway=null \
  --kube-context "$CONTEXT" --namespace "$DEPS_NAMESPACE" >/dev/null

# The MCP server for tests. It is in no chart, because only kind has it.
sed -e "s|image: mcp-fixture|image: $fixture_image|" -e "s|VERSION|$mcp_version|" dev/kind/mcp-fixture.yaml |
  kubectl --namespace "$DEPS_NAMESPACE" apply -f - >/dev/null

"$HELM" upgrade --install tada deploy/helm/tada --values deploy/helm/values-kind.yaml --set "image=$image" \
  --set "orchestratorWorker.image=$worker_image" \
  --set-string "forgejo.tokenVersion=$token_version" \
  --set-string "temporal.certificatesVersion=$(certificates_version)" \
  --set-string "modelGateway.configVersion=$config_version" \
  --set-string "mcpGateway.configVersion=$mcp_version" \
  --set-string "definitions.configVersion=$definitions_version" \
  --set-string "packageMirror.configVersion=$mirror_version" \
  --set "orchestratorWorker.sandboxes.namespace=$DEPS_NAMESPACE-sandboxes" \
  --set "envBuilder.namespace=$DEPS_NAMESPACE-builds" --set "envBuilder.agent=$agent_layer" \
  --kube-context "$CONTEXT" --namespace "$DEPS_NAMESPACE" --wait --timeout 5m >/dev/null || {
  kubectl --namespace "$DEPS_NAMESPACE" get pods >&2
  die "tada's services did not become ready"
}
echo "Installed $image"
echo "env-builder publishes snapshots every 5 minutes; 'make kind-snapshots' starts it now"
