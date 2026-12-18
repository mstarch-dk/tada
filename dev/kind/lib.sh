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
DEPS_NAMESPACE=tada # the backing services and tada's own
FORGEJO_ENV_FILE=dev/.env.forgejo-kind # tokens, like dev/.env.forgejo for compose

die() {
  echo "$0: $*" >&2
  exit 1
}

kubectl() { "$KUBECTL" --context "$CONTEXT" "$@"; }

cluster_exists() {
  local clusters
  clusters=$("$KIND" get clusters 2>/dev/null) || die "kind cannot list clusters; is Docker running?"
  grep -qx "$CLUSTER" <<<"$clusters"
}
