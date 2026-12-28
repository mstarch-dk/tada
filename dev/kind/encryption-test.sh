#!/usr/bin/env bash
# Show that nobody can read on the network between two nodes what one pod sends
# to another (ADR-0049). A pod asks one on another node with a text in the
# address; the network of that node must show the text to the pod, and only
# encrypted packets on its way in.
# Usage: dev/kind/encryption-test.sh   (normally run as part of: make kind-policies)
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh

PYTHON_IMAGE=python:3.13-alpine@sha256:2dafa4c95926379dcc636436837cce19e084c7c42cf65f141e011529febca06e
AGNHOST=registry.k8s.io/e2e-test-images/agnhost:2.68.0@sha256:bca0907778bb7505ffc553c3cc7ff58d0d532ba5529797546e080e931b25d062
NAMESPACE=tada-encryption-test # without policies

cluster_exists || die "there is no cluster; run 'make kind-up' first"
cleanup() { kubectl delete namespace "$NAMESPACE" --ignore-not-found "--wait=$1" >/dev/null; }
cleanup true
trap 'cleanup false' EXIT

kubectl create namespace "$NAMESPACE" >/dev/null
# pod <name> <node> <arguments>
pod() {
  kubectl --namespace "$NAMESPACE" apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Pod
metadata: {name: $1}
spec:
  nodeName: $2
  tolerations: [{operator: Exists}]
  terminationGracePeriodSeconds: 0
  automountServiceAccountToken: false
  containers: [{name: agnhost, image: "$AGNHOST", args: [$3]}]
YAML
}
pod client "$CLUSTER-worker" pause
pod server "$CLUSTER-worker2" 'netexec, --http-port=8080'
kubectl --namespace "$NAMESPACE" wait --for=condition=Ready pod --all --timeout=180s >/dev/null || die "the test pods did not start"
address=$(kubectl --namespace "$NAMESPACE" get pod server --output 'jsonpath={.status.podIP}')

text=readable-$(date +%s)
kubectl --namespace "$NAMESPACE" exec client -- sh -c \
  "for i in 1 2 3 4 5 6; do sleep 1; /agnhost connect --timeout=3s $address:8080 && wget -q -T 3 -O /dev/null 'http://$address:8080/echo?msg=$text' || echo \"request \$i failed\"; done" >&2 &
seen=$(docker run --rm --network "container:$CLUSTER-worker2" --cap-drop ALL --cap-add NET_RAW \
  --volume "$PWD/../../deploy/pilot/test/sniff.py:/sniff.py:ro" "$PYTHON_IMAGE" python /sniff.py 12 "$text")
wait $!

# First that the test would notice it: the interface of the pod shows the text.
grep -q '^lxc[^ ]* [0-9]* readable$' <<<"$seen" || die "the text does not arrive at the pod: $seen"
grep -q '^eth0 [0-9]* unreadable$' <<<"$seen" ||
  die "the text is readable between the nodes, or nothing passed there; a cluster from before a change of cilium-values.yaml needs 'make kind-up': $seen"
grep -q '^cilium_wg0 ' <<<"$seen" || die "nothing passed through WireGuard: $seen"
echo "ok    what a pod sends to another node is encrypted on the way"
