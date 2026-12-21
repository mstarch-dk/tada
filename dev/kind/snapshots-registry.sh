#!/usr/bin/env bash
# Start the registry of environment snapshots for kind, and tell the nodes
# where it is. Only env-builder may write to it: nginx asks for its login for
# everything but GET and HEAD. Its password is made here, once, and only the
# Secret of the job gets it (dev/kind/app.sh). Safe to repeat.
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
  password=$(head -c 24 /dev/urandom | base64 | tr -d '/+=')
  work=$(mktemp -d)
  trap 'rm -rf "$work"' EXIT
  cp snapshots-registry.conf "$work/nginx.conf"
  # {PLAIN}: nginx compares it as it is. Only for this local registry.
  printf '%s:{PLAIN}%s\n' "$SNAPSHOTS_WRITER" "$password" >"$work/writers"
  chmod 644 "$work/nginx.conf" "$work/writers"
  docker cp --quiet "$work/nginx.conf" "$SNAPSHOTS:/tmp/nginx.conf"
  docker cp --quiet "$work/writers" "$SNAPSHOTS:/tmp/writers"
fi
docker start "$SNAPSHOTS" >/dev/null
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
  curl --silent --fail --output /dev/null "http://localhost:$SNAPSHOTS_PORT/v2/" && exit 0
  sleep 1
done
die "the registry of snapshots does not answer on localhost:$SNAPSHOTS_PORT"
