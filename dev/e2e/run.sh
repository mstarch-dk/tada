#!/usr/bin/env bash
# Run the end-to-end test. The defaults are the addresses and local credentials
# of the compose stack; dev/kind/e2e.sh overrides them for the cluster.
# Usage: dev/e2e/run.sh [flags of go test]   (normally run as: make dev-e2e; for one
# test on a stack that is up: dev/lock.sh compose dev/e2e/run.sh -run TestFlow)
set -euo pipefail
cd "$(dirname "$0")/../.."

env_file=${FORGEJO_ENV_FILE:-dev/.env.forgejo}
FORGEJO_TOKEN=$(sed -n 's/^FORGEJO_BOT_TOKEN=//p' "$env_file")
FORGEJO_RUN_ADMIN_TOKEN=$(sed -n 's/^FORGEJO_RUN_ADMIN_TOKEN=//p' "$env_file")
FORGEJO_ADMIN_TOKEN=$(sed -n 's/^FORGEJO_ADMIN_TOKEN=//p' "$env_file")
GITHUB_STANDIN_ADMIN_TOKEN=$(sed -n 's/^GITHUB_STANDIN_ADMIN_TOKEN=//p' "$env_file")
GITHUB_STANDIN_BOT_TOKEN=$(sed -n 's/^GITHUB_STANDIN_BOT_TOKEN=//p' "$env_file")
export FORGEJO_TOKEN FORGEJO_RUN_ADMIN_TOKEN FORGEJO_ADMIN_TOKEN GITHUB_STANDIN_ADMIN_TOKEN GITHUB_STANDIN_BOT_TOKEN
export API_URL=${API_URL:-http://localhost:8080}
export MODEL_GATEWAY_URL=${MODEL_GATEWAY_URL:-http://localhost:8081}
export RUN_TOKEN_KEY=${RUN_TOKEN_KEY:-$PWD/dev/.run-token/private.pem}
source dev/schema/database-urls.sh
database_urls "${POSTGRES:-localhost:5432}"
export S3_ENDPOINT=${S3_ENDPOINT:-http://localhost:9000}
# The administrator. The services have users of their own.
export S3_ACCESS_KEY=${S3_ACCESS_KEY:-tada} S3_SECRET_KEY=${S3_SECRET_KEY:-tada-minio}
export TEMPORAL_ADDRESS=${TEMPORAL_ADDRESS:-localhost:7233}
export TEMPORAL_CERTIFICATES=${TEMPORAL_CERTIFICATES:-$PWD/dev/.temporal-tls}
export TEMPORAL_TLS=$TEMPORAL_CERTIFICATES/orchestrator-worker # who the tests are, for Temporal
export FORGEJO_URL=${FORGEJO_URL:-http://localhost:3000}
export GITHUB_STANDIN_URL=${GITHUB_STANDIN_URL:-http://localhost:3001}

# As an administrator on the server does it: without api and without a login.
export ON_SERVER=${ON_SERVER:-docker compose --file $PWD/dev/compose/compose.yaml --profile core --profile app exec --no-TTY orchestrator-worker /tmp/air/service}
# Runs a command in the container of a service, whose name takes the place of SERVICE.
export IN_SERVICE=${IN_SERVICE:-docker compose --file $PWD/dev/compose/compose.yaml --profile core --profile app exec --no-TTY SERVICE}
# Prints what the gateway has as keys of providers, which must be nothing.
export GATEWAY_KEYS=${GATEWAY_KEYS:-docker compose --file $PWD/dev/compose/compose.yaml --profile core --profile app exec --no-TTY model-gateway ls -A /run/provider-keys}
# The logs of all services, to look for secrets; empty for none.
export SERVICE_LOGS=${SERVICE_LOGS-docker compose --file $PWD/dev/compose/compose.yaml --profile * logs --no-color --no-log-prefix}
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

# The tests do not wait as long as production looks for something. In kind,
# e2e.sh does this.
if [[ -n $SANDBOX_NETWORK ]]; then
  # intervals <yes or empty> : start the services that look for something again
  intervals() {
    TADA_SHORT_INTERVALS=$1 docker compose --file dev/compose/compose.yaml --env-file "$env_file" --profile core --profile app \
      up --detach --no-deps --wait --wait-timeout 300 orchestrator-worker mcp-gateway integrations
  }
  before=${TADA_SHORT_INTERVALS-}
  trap 'intervals "$before" || echo "$0: the short intervals are still on; make dev-app-up sets them back" >&2' EXIT
  intervals yes
fi

# Other suites run beside this one, and it then needs more than the 10 minutes of go test.
"$GO" test -tags e2e -count 1 -timeout 15m -v ./dev/e2e "$@"
