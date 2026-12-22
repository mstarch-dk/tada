# Shared by the scripts in this directory; source it after `set -euo pipefail`.
# The tools come from tools.mk through the make targets.
# shellcheck shell=bash disable=SC2034

KIND=${KIND:-kind}
HELM=${HELM:-helm}
KUBECTL=${KUBECTL:-kubectl}

# The shared cluster of cluster.yaml, or another one such as tada-gvisor.
CLUSTER=${KIND_CLUSTER:-tada}
CONTEXT=kind-$CLUSTER # always passed, so another current context is never used
REGISTRY=tada-registry
REGISTRY_PORT=5001 # from dev/doctor/ports.go
# The registry of environment snapshots: a front that asks for a login, and the
# registry behind it (snapshots-registry.sh). Only env-builder may write.
SNAPSHOTS=tada-snapshots
SNAPSHOTS_STORE=tada-snapshots-store
SNAPSHOTS_PORT=5002 # from dev/doctor/ports.go
SNAPSHOTS_WRITER=env-builder
SNAPSHOTS_READER=snapshot-reader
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

# worker_access <namespace> <directory> : let a test on this machine use the API
# with the rights of the worker and no others
worker_access() {
  local view='kubectl config view --raw --minify --output'
  kubectl --namespace "$1" create token orchestrator-worker --duration=2h >"$2/token"
  $view 'jsonpath={.clusters[0].cluster.certificate-authority-data}' | base64 --decode >"$2/ca.crt"
  KUBERNETES_URL=$($view 'jsonpath={.clusters[0].cluster.server}')
  export KUBERNETES_URL KUBERNETES_CA=$2/ca.crt KUBERNETES_TOKEN=$2/token
}

# push <image> <name:tag> : put an image in the registry, and print its name there
# with the digest
push() {
  local repository=localhost:$REGISTRY_PORT/${2%:*}
  docker tag "$1" "localhost:$REGISTRY_PORT/$2"
  docker push --quiet "localhost:$REGISTRY_PORT/$2" >/dev/null
  docker image inspect --format '{{range .RepoDigests}}{{println .}}{{end}}' "$1" |
    grep -m 1 "^$repository@sha256:" || die "the registry gave no digest for $repository"
}

# registry_address : where a pod reaches the registry
registry_address() {
  docker container inspect --format '{{.NetworkSettings.Networks.kind.IPAddress}}' "$REGISTRY"
}

# snapshots_address : where a pod reaches the registry of snapshots
snapshots_address() {
  docker container inspect --format '{{.NetworkSettings.Networks.kind.IPAddress}}' "$SNAPSHOTS"
}

# snapshots_password <user> : the password of an account of that registry
snapshots_password() {
  docker exec "$SNAPSHOTS" sed -n "s/^$1:{PLAIN}//p" /tmp/readers
}

# snapshots_status <method> <user|user:password|-> <path> : what that registry
# answers on this machine. curl reads the login from a file, where other
# processes cannot see it.
snapshots_status() {
  local login=$2
  case $login in
    -) login='' ;;
    *:*) ;;
    *) login=$login:$(snapshots_password "$login") ;;
  esac
  curl --silent --output /dev/null --write-out '%{http_code}' --request "$1" \
    --config <([[ -z $login ]] || printf 'user = "%s"\n' "$login") "http://localhost:$SNAPSHOTS_PORT/$3" || true
}

# snapshot_reader <namespace> : put the login that may only read snapshots in a
# Secret there, in the format that the kubelet wants
snapshot_reader() {
  kubectl --namespace "$1" create secret generic snapshot-reader --dry-run=client --output yaml \
    --type kubernetes.io/dockerconfigjson --from-file=.dockerconfigjson=<(
      printf '{"auths":{"localhost:%s":{"username":"%s","password":"%s"}}}' \
        "$SNAPSHOTS_PORT" "$SNAPSHOTS_READER" "$(snapshots_password "$SNAPSHOTS_READER")"
    ) | kubectl --namespace "$1" apply -f - >/dev/null
}

cluster_exists() {
  local clusters
  clusters=$("$KIND" get clusters 2>/dev/null) || die "kind cannot list clusters; is Docker running?"
  grep -qx "$CLUSTER" <<<"$clusters"
}
