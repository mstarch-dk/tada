#!/usr/bin/env bash
# Run the end-to-end test. The defaults are the addresses and local credentials
# of the compose stack; dev/kind/e2e.sh overrides them for the cluster.
# Usage: dev/e2e/run.sh   (normally run as: make dev-e2e)
set -euo pipefail
cd "$(dirname "$0")/../.."

env_file=${FORGEJO_ENV_FILE:-dev/.env.forgejo}
FORGEJO_TOKEN=$(sed -n 's/^FORGEJO_BOT_TOKEN=//p' "$env_file")
FORGEJO_RUN_ADMIN_TOKEN=$(sed -n 's/^FORGEJO_RUN_ADMIN_TOKEN=//p' "$env_file")
FORGEJO_ADMIN_TOKEN=$(sed -n 's/^FORGEJO_ADMIN_TOKEN=//p' "$env_file")
export FORGEJO_TOKEN FORGEJO_RUN_ADMIN_TOKEN FORGEJO_ADMIN_TOKEN
export API_URL=${API_URL:-http://localhost:8080}
export MODEL_GATEWAY_URL=${MODEL_GATEWAY_URL:-http://localhost:8081}
export RUN_TOKEN_KEY=${RUN_TOKEN_KEY:-$PWD/dev/.run-token/private.pem}
export DATABASE_URL=${DATABASE_URL:-postgres://tada:tada@localhost:5432/tada?sslmode=disable}
export S3_ENDPOINT=${S3_ENDPOINT:-http://localhost:9000}
# The administrator. The services have users of their own.
export S3_ACCESS_KEY=${S3_ACCESS_KEY:-tada} S3_SECRET_KEY=${S3_SECRET_KEY:-tada-minio}
export TEMPORAL_ADDRESS=${TEMPORAL_ADDRESS:-localhost:7233}
export TEMPORAL_CERTIFICATES=${TEMPORAL_CERTIFICATES:-$PWD/dev/.temporal-tls}
export FORGEJO_URL=${FORGEJO_URL:-http://localhost:3000}

# As an administrator on the server does it: without api and without a login.
export STOP_ALL_RUNS=${STOP_ALL_RUNS:-docker compose --file $PWD/dev/compose/compose.yaml --profile core --profile app exec --no-TTY orchestrator-worker /tmp/air/service stop-all-runs}
export GO=${GO:-go}
export DEX_URL=${DEX_URL-http://localhost:5556/dex} # the profile auth

export GRAFANA_URL=${GRAFANA_URL-http://localhost:3002} # the profile obs; empty for none

# Docker sandboxes join this network. In kind it is empty, and e2e.sh there
# gives the tests the Kubernetes API.
export SANDBOX_NETWORK=${SANDBOX_NETWORK-tada_default}
if [[ -n $SANDBOX_NETWORK ]]; then
  SANDBOX_IMAGE=$(docker build --quiet --file deploy/Dockerfile .)
  export SANDBOX_IMAGE
  deploy/release-check.sh "$SANDBOX_IMAGE"
fi

exec "$GO" test -tags e2e -count 1 -v ./dev/e2e
