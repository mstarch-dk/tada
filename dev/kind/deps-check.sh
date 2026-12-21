#!/usr/bin/env bash
# Connect to every backing service in the kind cluster from another pod, through
# its Service and with its credentials, and compare the names of databases and
# buckets with what the compose stack creates.
# Usage: dev/kind/deps-check.sh   (normally run as: make kind-deps-check)
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh

cluster_exists || die "there is no cluster; run 'make kind-up' first"
kubectl --namespace "$DEPS_NAMESPACE" get service postgres >/dev/null 2>&1 ||
  die "the backing services are not installed; run 'make kind-deps' first"

remove_pod() { kubectl --namespace "$DEPS_NAMESPACE" delete --filename deps-check.yaml --ignore-not-found >/dev/null; }
remove_pod
trap remove_pod EXIT
kubectl --namespace "$DEPS_NAMESPACE" apply -f deps-check.yaml >/dev/null
kubectl --namespace "$DEPS_NAMESPACE" wait --for=condition=Ready pod/deps-check --timeout=180s >/dev/null ||
  die "the pod that runs the checks did not start"

# in_pod <container> <command...>
in_pod() {
  local container=$1
  shift
  kubectl --namespace "$DEPS_NAMESPACE" exec deps-check --container "$container" -- "$@"
}

failed=0
# check <description> <expected output> <command...>
check() {
  local what=$1 want=$2 got
  shift 2
  if got=$("$@" 2>&1) && [ "$got" = "$want" ]; then
    printf 'ok    %s\n' "$what"
  else
    printf 'FAIL  %s\n      want: %s\n      got:  %s\n' "$what" "${want//$'\n'/ }" "${got//$'\n'/ }"
    failed=1
  fi
}

# psql_as <role> <database> <sql>
psql_as() {
  # shellcheck disable=SC2016 # expanded in the pod
  in_pod postgres sh -c 'PGCONNECT_TIMEOUT=5 PGPASSWORD=$(cat "/credentials/$1") psql -h postgres -U "$1" -d "$2" -XAtc "$3"' \
    sh "$@"
}
buckets() { in_pod minio mc ls --json minio | jq -r .key | tr -d / | sort; }
object_round_trip() {
  # shellcheck disable=SC2016 # expanded in the pod
  in_pod minio sh -ec '
    object=minio/artifacts/deps-check
    echo works | mc pipe --quiet "$object" >/dev/null
    mc cat "$object"
    mc rm --quiet "$object" >/dev/null'
}
namespace_state() { in_pod temporal temporal operator namespace describe --namespace default --output json | jq -r .namespaceInfo.state; }
forgejo_health() { in_pod minio curl -fsS --max-time 10 "http://$1:3000/api/healthz" | jq -r .status; }

# The databases and their owners, as compose creates them.
databases=$(
  {
    echo 'tada tada_migrator' # from POSTGRES_DB and roles.sh
    sed -nE 's/^CREATE DATABASE ([a-z_]+) OWNER ([a-z_]+);$/\1 \2/p' ../compose/init/postgres.sql
  } | sort
)
bucket_script=../../deploy/helm/tada-deps/charts/minio/files/buckets.sh # also mounted by compose
expected_buckets=$(sed -nE '/^mc mb/,/[^\\]$/s#.*local/([a-z-]+).*#\1#p' "$bucket_script" | sort -u)
[ -n "$expected_buckets" ] || die "found no buckets in $bucket_script"

check 'Postgres has the databases and owners of compose' "$databases" psql_as tada tada \
  "SELECT datname || ' ' || pg_get_userbyid(datdba) FROM pg_database
   WHERE datname <> 'postgres' AND NOT datistemplate ORDER BY datname COLLATE \"C\""
while read -r database owner; do
  check "Postgres accepts $owner on $database" "$owner" psql_as "$owner" "$database" 'SELECT current_user'
done <<<"$databases"
check 'Postgres offers pgvector' vector psql_as tada tada \
  "SELECT name FROM pg_available_extensions WHERE name = 'vector'"
check 'Temporal has the namespace default' NAMESPACE_STATE_REGISTERED namespace_state
check 'Temporal UI answers' 200 in_pod minio curl -fsS --max-time 10 -o /dev/null -w '%{http_code}' http://temporal-ui:8080/healthz
check 'Forgejo (staging) and its database are healthy' pass forgejo_health forgejo
check 'Forgejo (GitHub stand-in) and its database are healthy' pass forgejo_health github-standin
check 'MinIO has the buckets of compose' "$expected_buckets" buckets
check 'MinIO stores and returns an object' works object_round_trip

((failed == 0)) || die "not every backing service works"
