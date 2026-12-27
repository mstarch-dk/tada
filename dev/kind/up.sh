#!/usr/bin/env bash
# Create the kind cluster with Cilium and a local image registry. Safe to repeat.
# Usage: dev/kind/up.sh   (normally run as: make kind-up)
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh

CILIUM_VERSION=1.20.6
REGISTRY_IMAGE=registry:3.1.4@sha256:5899cc96578f6bebce9d7cf8a910ced5f15b42ca5914544d2552ba8e89cfb92a
TIMEOUT=300s # per step that waits

if cluster_exists; then
  echo "Cluster $CLUSTER exists; updating it. To change cluster.yaml, run 'make kind-down' first."
  "$KIND" export kubeconfig --name "$CLUSTER" --quiet
  kubectl get --raw /readyz >/dev/null ||
    die "the cluster does not answer, perhaps after a restart of Docker; run 'make kind-down' and 'make kind-up'"
else
  # No --wait: nodes become ready only once Cilium runs.
  "$KIND" create cluster --config cluster.yaml
fi

# The registry is not part of the cluster for kind, so the label lets
# `make doctor` recognise its port as tada's own.
if ! docker container inspect "$REGISTRY" >/dev/null 2>&1; then
  docker run --detach --quiet --name "$REGISTRY" --label tada.component=kind-registry \
    --network kind --publish "127.0.0.1:$REGISTRY_PORT:5000" "$REGISTRY_IMAGE" >/dev/null
fi
docker start "$REGISTRY" >/dev/null

# In a node, localhost is the node itself. This makes containerd fetch
# localhost:5001/... from the registry, so an image has one name everywhere.
for node in $("$KIND" get nodes --name "$CLUSTER"); do
  docker exec -i "$node" sh -c "mkdir -p /etc/containerd/certs.d/localhost:$REGISTRY_PORT &&
    cat >/etc/containerd/certs.d/localhost:$REGISTRY_PORT/hosts.toml" <<<"[host.\"http://$REGISTRY:5000\"]"
done
./snapshots-registry.sh
# Tells tools such as Tilt where the registry is.
kubectl apply -f - >/dev/null <<YAML
apiVersion: v1
kind: ConfigMap
metadata:
  name: local-registry-hosting
  namespace: kube-public
data:
  localRegistryHosting.v1: |
    host: "localhost:$REGISTRY_PORT"
    help: "https://kind.sigs.k8s.io/docs/user/local-registry/"
YAML

echo "Installing Cilium $CILIUM_VERSION"
"$HELM" upgrade --install cilium cilium --repo https://helm.cilium.io --version "$CILIUM_VERSION" \
  --kube-context "$CONTEXT" --namespace kube-system --values cilium-values.yaml \
  --wait --timeout "$TIMEOUT" >/dev/null

kubectl wait --for=condition=Ready nodes --all --timeout="$TIMEOUT" >/dev/null
kubectl --namespace kube-system rollout status deployment/coredns --timeout="$TIMEOUT" >/dev/null
for pod in $(kubectl --namespace kube-system get pods --selector k8s-app=cilium --output name); do
  kubectl --namespace kube-system exec "$pod" --container cilium-agent -- cilium status --brief >/dev/null ||
    die "Cilium is not healthy in $pod; see: kubectl --namespace kube-system exec $pod -- cilium status"
done

# On a machine with DMI data, which WSL2 does not have, kind covers two files in
# /sys. The kernel then refuses a new /sys in a user namespace, and so every
# sandbox. The covers only hide the hardware, so the node for sandboxes does without.
for node in $(kubectl get nodes --selector tada/pool=sandbox --output 'jsonpath={.items[*].metadata.name}'); do
  docker exec "$node" sh -c 'grep -o " /sys/[^ ]*/dmi/id/product_[a-z]* " /proc/self/mountinfo | sort -r | xargs -r -n 1 umount'
done

echo
kubectl get nodes --label-columns tada/pool
echo
echo "Cilium              healthy on every node"
echo "kubectl context     $CONTEXT"
echo "Image registry      localhost:$REGISTRY_PORT"
echo "Snapshot registry   localhost:$SNAPSHOTS_PORT, only with a login: snapshot-reader reads, env-builder writes"
echo "Ingress ports       8088 (HTTP), 8443 (HTTPS); no ingress controller is installed"
