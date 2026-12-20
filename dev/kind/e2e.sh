#!/usr/bin/env bash
# Run the end-to-end test and the test of the protected paths against the services in the kind cluster.
# TESTS=no or PROTECTED_PATHS=no leaves out that part.
# Usage: dev/kind/e2e.sh   (normally run as: make kind-e2e)
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh
source ./forward.sh

api=$(forward api 8080)
gateway=$(forward model-gateway 8080)
postgres=$(forward postgres 5432)
minio=$(forward minio 9000)
temporal=$(forward temporal 7233)
forgejo=$(forward forgejo 3000)
standin=$(forward github-standin 3000)

if [[ ${TESTS:-} != no ]]; then
  # The image in the cluster has the development login, so it must not pass.
  if found=$(../../deploy/release-check.sh tada:kind 2>&1) || [[ $found != *devauth* ]]; then
    die "the release check does not notice the development login: $found"
  fi
  API_URL=http://localhost:$api MODEL_GATEWAY_URL=http://localhost:$gateway S3_ENDPOINT=http://localhost:$minio FORGEJO_URL=http://localhost:$forgejo \
    DATABASE_URL="postgres://tada:tada@localhost:$postgres/tada?sslmode=disable" \
    STOP_ALL_RUNS="$KUBECTL --context $CONTEXT --namespace $DEPS_NAMESPACE exec deployment/orchestrator-worker -- orchestrator-worker stop-all-runs" \
    TEMPORAL_ADDRESS=localhost:$temporal FORGEJO_ENV_FILE=$FORGEJO_ENV_FILE DEX_URL='' GRAFANA_URL='' SANDBOX_NETWORK='' ../e2e/run.sh
fi

if [[ ${PROTECTED_PATHS:-} != no ]]; then
  SEED_FORGEJO_URL=http://localhost:$forgejo SEED_GITHUB_STANDIN_URL=http://localhost:$standin \
    SEED_ENV_FILE=$PWD/../../$FORGEJO_ENV_FILE ../seed/protected-paths-test.sh
fi
