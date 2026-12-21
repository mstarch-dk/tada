#!/usr/bin/env bash
# Run the test of the Kubernetes sandboxes under gVisor (TASK-15), in a kind
# cluster of its own: tada-gvisor, from gvisor-cluster.yaml. The shared cluster
# tada is not touched; the registry tada-registry is shared, as in up.sh.
#
# gVisor comes from the host, as docs/dev-setup.md#gvisor installs it for
# Docker: GVISOR=/opt/gvisor/<release>, with runsc, containerd-shim-runsc-v1 and
# gvisor-bin. Nothing is installed on the host. The cluster is deleted at the
# end, also after a failure; KEEP=1 keeps it for a look.
# Usage: dev/kind/gvisor.sh [-run <tests>]   (normally run as: make kind-gvisor-test)
set -euo pipefail
cd "$(dirname "$0")"
export KIND_CLUSTER=tada-gvisor
source ./lib.sh

CILIUM_VERSION=1.20.6 # as in up.sh
REGISTRY_IMAGE=registry:3.1.4@sha256:5899cc96578f6bebce9d7cf8a910ced5f15b42ca5914544d2552ba8e89cfb92a
GVISOR=${GVISOR:-/opt/gvisor/20261214.0}
TIMEOUT=300s

for file in runsc containerd-shim-runsc-v1 gvisor-bin; do
  [[ -e $GVISOR/$file ]] || die "$GVISOR/$file is missing; docs/dev-setup.md#gvisor says how to install gVisor"
done

delete() {
  if [[ ${KEEP:-} == 1 ]]; then
    echo "Kept the cluster $CLUSTER; delete it with: $KIND delete cluster --name $CLUSTER"
  else
    "$KIND" delete cluster --name "$CLUSTER" >/dev/null 2>&1 || true
  fi
}
cluster_exists && "$KIND" delete cluster --name "$CLUSTER" # left from a run with KEEP=1
trap delete EXIT
"$KIND" create cluster --config gvisor-cluster.yaml

if ! docker container inspect "$REGISTRY" >/dev/null 2>&1; then
  docker run --detach --quiet --name "$REGISTRY" --label tada.component=kind-registry \
    --network kind --publish "127.0.0.1:$REGISTRY_PORT:5000" "$REGISTRY_IMAGE" >/dev/null
fi
docker start "$REGISTRY" >/dev/null
for node in $("$KIND" get nodes --name "$CLUSTER"); do
  docker exec -i "$node" sh -c "mkdir -p /etc/containerd/certs.d/localhost:$REGISTRY_PORT &&
    cat >/etc/containerd/certs.d/localhost:$REGISTRY_PORT/hosts.toml" <<<"[host.\"http://$REGISTRY:5000\"]"
done

# The node for sandboxes gets gVisor. kind's nodes use cgroups through systemd,
# and so must runsc.
sandbox_node=$CLUSTER-worker
for file in runsc containerd-shim-runsc-v1 gvisor-bin; do
  docker cp "$GVISOR/$file" "$sandbox_node:/usr/local/bin/"
done
docker exec -i "$sandbox_node" sh -c 'cat >/etc/containerd/runsc.toml' <<'TOML'
[runsc_config]
  systemd-cgroup = "true"
TOML
docker exec -i "$sandbox_node" sh -c 'cat >>/etc/containerd/config.toml' <<'TOML'

[plugins."io.containerd.grpc.v1.cri".containerd.runtimes.runsc]
  runtime_type = "io.containerd.runsc.v1"
  [plugins."io.containerd.grpc.v1.cri".containerd.runtimes.runsc.options]
    TypeUrl = "io.containerd.runsc.v1.options"
    ConfigPath = "/etc/containerd/runsc.toml"
TOML
# The other one has a handler runsc that is runc: a node that was set up wrong.
docker exec -i "$CLUSTER-worker2" sh -c 'cat >>/etc/containerd/config.toml' <<'TOML'

[plugins."io.containerd.grpc.v1.cri".containerd.runtimes.runsc]
  runtime_type = "io.containerd.runc.v2"
  base_runtime_spec = "/etc/containerd/cri-base.json"
  [plugins."io.containerd.grpc.v1.cri".containerd.runtimes.runsc.options]
    SystemdCgroup = true
TOML
for node in "$sandbox_node" "$CLUSTER-worker2"; do
  docker exec "$node" systemctl restart containerd
done
docker exec "$sandbox_node" runsc --version | head -n 1


# The stand-ins run on the control plane.
kubectl taint nodes "$CLUSTER-control-plane" node-role.kubernetes.io/control-plane- >/dev/null
# gVisor has a network stack of its own, so Cilium's load balancing at the
# socket never sees a connection to a Service. With this, Cilium translates the
# address of a Service in the packets of pods, as kube-proxy would. A real
# cluster with gVisor needs the same.
echo "Installing Cilium $CILIUM_VERSION"
"$HELM" upgrade --install cilium cilium --repo https://helm.cilium.io --version "$CILIUM_VERSION" \
  --kube-context "$CONTEXT" --namespace kube-system --values cilium-values.yaml \
  --set k8sServiceHost="$CLUSTER-control-plane" --set socketLB.hostNamespaceOnly=true \
  --wait --timeout "$TIMEOUT" >/dev/null
kubectl wait --for=condition=Ready nodes --all --timeout="$TIMEOUT" >/dev/null
kubectl --namespace kube-system rollout status deployment/coredns --timeout="$TIMEOUT" >/dev/null
# Under gVisor the containers of a pod share one sandbox, which only the cgroup
# of the pod limits, and Kubernetes forbids swap only for each container. On a
# machine with swap, a sandbox at its limit on memory would swap instead of
# ending. A real node has no swap; this takes it away from the pods here.
docker exec "$sandbox_node" sh -c 'echo 0 >/sys/fs/cgroup/kubelet.slice/kubelet-kubepods.slice/memory.swap.max'

# With a run of OpenHands, whose model-gateway needs a database with the schema.
export HANDLER=runsc AGENT=1 GOOSE=${GOOSE:-goose}
../schema/with-postgres.sh sh -c 'GOOSE_DRIVER=postgres GOOSE_DBSTRING="$MIGRATE_DATABASE_URL" GOOSE_MIGRATION_DIR=db/migrations \
  "$GOOSE" up >/dev/null && dev/kind/sandbox-test.sh "$@"' sh "$@"
