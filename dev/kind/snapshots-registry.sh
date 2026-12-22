#!/usr/bin/env bash
# Start the registry of environment snapshots for kind, and tell the nodes
# where it is. nginx asks everybody for a login: snapshot-reader may only read,
# for the worker and the nodes, and env-builder alone may write. The passwords
# are made here, once, and dev/kind/app.sh puts them in Secrets. Safe to repeat;
# it also brings a registry from before a change of its configuration up to date.
# Usage: dev/kind/snapshots-registry.sh   (up.sh and deps.sh run it)
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh

REGISTRY_IMAGE=registry:3.1.4@sha256:5899cc96578f6bebce9d7cf8a910ced5f15b42ca5914544d2552ba8e89cfb92a
NGINX_IMAGE=nginxinc/nginx-unprivileged:1.31.7-alpine-slim@sha256:a8cb0f33d51fa107c96fd2bd3a71aaf564ec131e9d2bdf8700944f0ed8b170d7

# The front owns the network namespace, on the network of kind; the registry
# shares it and listens on its loopback, also with its port for debugging.
if ! docker container inspect "$SNAPSHOTS" >/dev/null 2>&1; then
  docker create --quiet --name "$SNAPSHOTS" --label tada.component=kind-registry --network kind \
    --publish "127.0.0.1:$SNAPSHOTS_PORT:5000" "$NGINX_IMAGE" nginx -g 'daemon off;' -c /tmp/nginx.conf >/dev/null
fi
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/old" "$work/new"
for file in nginx.conf writers readers; do
  docker cp --quiet "$SNAPSHOTS:/tmp/$file" "$work/old/$file" 2>/dev/null || true # a new one has none
done
# account <user> <file> : its line, with a new password if there is none yet.
# {PLAIN}: nginx compares it as it is. Only for this local registry.
account() {
  grep "^$1:" "$work/old/$2" 2>/dev/null ||
    printf '%s:{PLAIN}%s\n' "$1" "$(head -c 24 /dev/urandom | base64 | tr -d '/+=')"
}
cp snapshots-registry.conf "$work/new/nginx.conf"
account "$SNAPSHOTS_WRITER" writers >"$work/new/writers"
{
  account "$SNAPSHOTS_READER" readers
  cat "$work/new/writers"
} >"$work/new/readers"
chmod 644 "$work/new/"*
changed=''
for file in nginx.conf writers readers; do
  cmp --silent "$work/old/$file" "$work/new/$file" && continue
  docker cp --quiet "$work/new/$file" "$SNAPSHOTS:/tmp/$file"
  changed=1
done
running=$(docker container inspect --format '{{.State.Running}}' "$SNAPSHOTS")
docker start "$SNAPSHOTS" >/dev/null
[[ $running != true || -z $changed ]] || docker exec "$SNAPSHOTS" nginx -s reload -c /tmp/nginx.conf 2>/dev/null
if ! docker container inspect "$SNAPSHOTS_STORE" >/dev/null 2>&1; then
  # Deleting is how a snapshot is withdrawn.
  docker run --detach --quiet --name "$SNAPSHOTS_STORE" --label tada.component=kind-registry \
    --network "container:$SNAPSHOTS" --env REGISTRY_HTTP_ADDR=127.0.0.1:5005 --env REGISTRY_HTTP_DEBUG_ADDR=127.0.0.1:5001 \
    --env REGISTRY_STORAGE_DELETE_ENABLED=true "$REGISTRY_IMAGE" >/dev/null
fi
docker start "$SNAPSHOTS_STORE" >/dev/null

# The same name on the nodes as on this machine, as for the other registry.
for node in $("$KIND" get nodes --name "$CLUSTER"); do
  docker exec -i "$node" sh -c "mkdir -p /etc/containerd/certs.d/localhost:$SNAPSHOTS_PORT &&
    cat >/etc/containerd/certs.d/localhost:$SNAPSHOTS_PORT/hosts.toml" <<<"[host.\"http://$SNAPSHOTS:5000\"]"
done

for _ in $(seq 30); do
  [[ $(snapshots_status GET - v2/) == 401 && $(snapshots_status GET "$SNAPSHOTS_READER" v2/) == 200 ]] && exit 0
  sleep 1
done
die "the registry of snapshots does not answer on localhost:$SNAPSHOTS_PORT, or not only with a login"
