#!/usr/bin/env bash
# Show what the network policies of tada allow, from pods that stand in the place
# of a sandbox and of each service: every port of every service, and the
# Kubernetes API. Then show that Temporal refuses a caller that the network lets
# through but that has no certificate, and that only env-builder may write to
# the registry of snapshots.
# The services must be installed; the test changes nothing in them.
# Usage: dev/kind/policies-test.sh   (normally run as: make kind-policies)
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh
source ./forward.sh

OUTSIDE=tada-policies-test # a namespace without policies
EXTERNAL=1.1.1.1:443       # an address, so that blocked DNS cannot be the reason
# What each service may reach, as client:server:port. Written out, and not read
# from the chart: otherwise a mistake there would also be in the test.
ALLOWED='
api:temporal:7233 api:postgres:5432 api:minio:9000
orchestrator-worker:temporal:7233 orchestrator-worker:postgres:5432 orchestrator-worker:minio:9000 orchestrator-worker:forgejo:3000
orchestrator-worker:snapshots:5000 orchestrator-worker:kubernetes-service:443 orchestrator-worker:kubernetes-api:6443
env-builder:snapshots:5000 env-builder:registry:5000 env-builder:github-standin:3000 env-builder:external:443
env-builder:kubernetes-service:443 env-builder:kubernetes-api:6443
model-gateway:postgres:5432 model-gateway:minio:9000 model-gateway:external:443
package-mirror:external:443
audit-copier:postgres:5432 audit-copier:minio:9000
integrations:postgres:5432 integrations:forgejo:3000 integrations:github-standin:3000 integrations:external:443
temporal:postgres:5432
temporal-ui:temporal:7233
temporal-namespace:temporal:7233
postgres-databases:postgres:5432
forgejo:postgres:5432
github-standin:postgres:5432
postgres: minio:
'
in_namespace() { kubectl --namespace "$DEPS_NAMESPACE" "$@"; }

cluster_exists || die "there is no cluster; run 'make kind-up' first"
in_namespace get networkpolicy default-deny >/dev/null 2>&1 ||
  die "the network policies are not installed; run 'make kind-deps' first"
cleanup() {
  in_namespace delete pod --selector tada/test=policies --ignore-not-found "--wait=$1" >/dev/null
  kubectl delete namespace "$OUTSIDE" --ignore-not-found "--wait=$1" >/dev/null
}
cleanup true
answers=$(mktemp -d)
trap 'cleanup false; stop_forwards; rm -rf "$answers"' EXIT

kubectl create namespace "$OUTSIDE" >/dev/null
clients=$(tr -s ' ' '\n' <<<"$ALLOWED" | sed -n 's/:.*//p' | sort -u)
sandbox=$(sed '/^---$/,$d' policies-test.yaml)
in_namespace apply -f - >/dev/null <<<"$sandbox"
sed '1,/^---$/d' policies-test.yaml | kubectl apply -f - >/dev/null
for client in $clients; do
  # It has the label of the service, and so its policies. It is never ready, so
  # that the Service sends nothing to it.
  in_namespace apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: policies-test-$client
  labels: {tada/test: policies, app: $client}
spec:
  terminationGracePeriodSeconds: 0
  automountServiceAccountToken: false
  enableServiceLinks: false
  containers:
    - name: agnhost
      image: registry.k8s.io/e2e-test-images/agnhost:2.68.0@sha256:bca0907778bb7505ffc553c3cc7ff58d0d532ba5529797546e080e931b25d062
      args: [pause]
      readinessProbe: {exec: {command: ["false"]}, periodSeconds: 3600}
YAML
done
in_namespace wait --for='jsonpath={.status.phase}=Running' pod --selector tada/test=policies --timeout=180s >/dev/null &&
  kubectl --namespace "$OUTSIDE" wait --for=condition=Ready pod --all --timeout=180s >/dev/null ||
  die "the test pods did not start"

# Every port that a real pod opens, as name:port=address. Addresses of pods and
# not of Services: a Service does not have all ports, and names need DNS.
targets=$(in_namespace get pods --selector 'app,!tada/test' --field-selector status.phase=Running --output json | jq -r '
  .items[] | .metadata.labels.app as $app | .status.podIP as $ip
  | [.spec.containers[].ports[]?.containerPort] + (if $app == "temporal" then [7234, 7235, 7239, 7243, 6933, 6934, 6935, 6939] else [] end)
  | .[] | "\($app):\(.)=\($ip):\(.)"')
for server in temporal:7233 postgres:5432 minio:9000 forgejo:3000; do
  grep -q "^$server=" <<<"$targets" || die "$server does not run"
done
node=$(in_namespace get pod policies-test-sandbox --output 'jsonpath={.status.hostIP}')
control_plane=$(kubectl get node --selector node-role.kubernetes.io/control-plane \
  --output 'jsonpath={.items[0].status.addresses[?(@.type=="InternalIP")].address}')
targets+="
kubernetes-service:443=$(kubectl --namespace default get service kubernetes --output 'jsonpath={.spec.clusterIP}'):443
kubernetes-api:6443=$control_plane:6443
kubelet:10250=$node:10250
registry:5000=$(registry_address):5000
snapshots:5000=$(snapshots_address):5000
external:443=$EXTERNAL"

# connect <namespace> <pod> : "target open|blocked|<error>" for each target.
# agnhost prints TIMEOUT when packets are dropped. Any other error, such as
# REFUSED, is not proof of a policy.
connect() {
  # shellcheck disable=SC2016 # expanded in the pod
  kubectl --namespace "$1" exec --stdin "$2" --container agnhost -- sh -c '
    while IFS="=" read -r name address; do
      {
        if out=$(/agnhost connect --timeout=3s "$address" 2>&1); then got=open
        elif [ "${out#*TIMEOUT}" != "$out" ]; then got=blocked
        else got="error:$(echo "$out" | tr -s " \n" _)"; fi
        echo "$name $got"
      } &
    done
    wait' <<<"$targets"
}

failed=0
# expect <description> <allowed targets> <results>
expect() {
  local what=$1 allowed=" $2 " name got want wrong='' open='' count=0
  while read -r name got; do
    want=blocked
    [[ $allowed != *" $name "* ]] || want=open
    [ "$got" = "$want" ] || wrong+=" $name is $got;"
    [ "$got" != open ] || open+=" $name"
    count=$((count + 1))
  done <<<"$3"
  if [ -z "$wrong" ] && [ "$count" = "$(wc -l <<<"$targets")" ]; then
    printf 'ok    %-20s of %d ports, open:%s\n' "$what" "$count" "${open:- none}"
  else
    printf 'FAIL  %-20s%s %d results\n' "$what" "$wrong" "$count"
    failed=1
  fi
}

# All clients at the same time, because each waits for the same time limit. A
# client without results fails in expect, which counts them.
for client in sandbox $clients; do
  connect "$DEPS_NAMESPACE" "policies-test-$client" >"$answers/$client" &
done
connect "$OUTSIDE" policies-test-outsider >"$answers/outsider" &
wait

expect 'a sandbox' '' "$(<"$answers/sandbox")"
# Shows that the Kubernetes API and the internet do answer when nothing denies them.
expect 'another namespace' 'kubernetes-service:443 kubernetes-api:6443 kubelet:10250 registry:5000 snapshots:5000 external:443' "$(<"$answers/outsider")"
for client in $clients; do
  allowed=$(tr -s ' ' '\n' <<<"$ALLOWED" | sed -n "s/^$client://p" | tr '\n' ' ')
  expect "$client" "$allowed" "$(<"$answers/$client")"
done

# The network is one barrier and the certificate the other. A port forward goes
# around the policies, so here only the certificate is left.
certificates=../.temporal-tls
# handshake <port> <option...> : what Temporal says to this client
handshake() {
  local port=$1
  shift
  { sleep 1; } | timeout 10 openssl s_client -connect "localhost:$port" -servername temporal -verify_return_error \
    -CAfile "$certificates/ca.crt" "$@" 2>&1 || true
}
temporal=$(in_namespace get pods --selector 'app=temporal,!tada/test' --output 'jsonpath={.items[0].metadata.name}')
ports='7233 7234 7235 7239 7243 6933 6934 6935 6939'
for port in $ports; do
  {
    local_port=$(forward_pod "$temporal" "$port")
    handshake "$local_port" >"$answers/$port-without"
    handshake "$local_port" -cert "$certificates/api/tls.crt" -key "$certificates/api/tls.key" >"$answers/$port-with"
  } &
done
wait
for port in $ports; do
  # Without a file, such as after a forward that failed, the test fails.
  without=$(cat "$answers/$port-without" || true)
  with=$(cat "$answers/$port-with" || true)
  if grep -q 'alert certificate required' <<<"$without" && grep -q 'Verification: OK' <<<"$with" && ! grep -q alert <<<"$with"; then
    echo "ok    temporal:$port refuses a caller without a certificate, and accepts that of api"
  else
    printf 'FAIL  temporal:%s\n      without: %s\n      with: %s\n' "$port" "$(grep -i 'alert\|error\|verif' <<<"$without")" "$(grep -i 'alert\|error\|verif' <<<"$with")"
    failed=1
  fi
done

# Everybody that reaches the registry of snapshots may read, as the nodes do;
# only the login of env-builder may write. The registry behind the front
# listens only on its loopback, so this is the only way in.
# status <method> <user:password|-> : what the registry answers
status() {
  local login=()
  [[ $2 == - ]] || login=(--user "$2")
  curl --silent --output /dev/null --write-out '%{http_code}' --request "$1" "${login[@]}" \
    "http://localhost:$SNAPSHOTS_PORT/v2/tada-environment/blobs/uploads/"
}
writer=$SNAPSHOTS_WRITER:$(in_namespace get secret snapshot-writer --output 'jsonpath={.data.password}' | base64 --decode)
got="read $(curl --silent --output /dev/null --write-out '%{http_code}' "http://localhost:$SNAPSHOTS_PORT/v2/")"
got+=" write $(status POST -) wrong $(status POST "$SNAPSHOTS_WRITER:guessed") delete $(status DELETE -)"
got+=" writer $(status POST "$writer")"
if [[ $got == 'read 200 write 401 wrong 401 delete 401 writer 202' ]]; then
  echo "ok    the registry of snapshots lets everybody read, and only env-builder write"
else
  echo "FAIL  the registry of snapshots: $got, want read 200 write 401 wrong 401 delete 401 writer 202"
  failed=1
fi
# No other pod gets the login.
holders=$(in_namespace get deployments,statefulsets,daemonsets,cronjobs,jobs,pods --output json | jq -r '
  .items[] | select(tostring | contains("\"snapshot-writer\"")) | .metadata.name' |
  grep -v '^env-builder\(-.*\)\?$' || true)
if [[ -z $holders ]]; then
  echo "ok    only env-builder has the login for the registry of snapshots"
else
  echo "FAIL  the login for the registry of snapshots is also in:" $holders
  failed=1
fi

((failed == 0)) || die "the connections are not as documented in docs/architecture/services.md"
