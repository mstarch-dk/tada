# Shared by the scripts in this directory; source it after `set -euo pipefail`.
# The tools come from tools.mk through the make targets.
# shellcheck shell=bash disable=SC2034

KIND=${KIND:-kind}
HELM=${HELM:-helm}
KUBECTL=${KUBECTL:-kubectl}

CLUSTER=tada          # also the name in cluster.yaml
CONTEXT=kind-$CLUSTER # always passed, so another current context is never used
REGISTRY=tada-registry
REGISTRY_PORT=5001 # from dev/doctor/ports.go
# The backing services and tada's own. Set another one for a trial next to them.
DEPS_NAMESPACE=${DEPS_NAMESPACE:-tada}
FORGEJO_ENV_FILE=dev/.env.forgejo-kind # tokens, like dev/.env.forgejo for compose

die() {
  echo "$0: $*" >&2
  exit 1
}

kubectl() { "$KUBECTL" --context "$CONTEXT" "$@"; }

# certificates_version : changes when a certificate for Temporal does. Pods get it
# as an annotation, because not all of them read a new file.
certificates_version() {
  kubectl --namespace "$DEPS_NAMESPACE" get secret --selector tada/certificate=temporal \
    --output jsonpath='{range .items[*]}{.metadata.resourceVersion}-{end}'
}

cluster_exists() {
  local clusters
  clusters=$("$KIND" get clusters 2>/dev/null) || die "kind cannot list clusters; is Docker running?"
  grep -qx "$CLUSTER" <<<"$clusters"
}
