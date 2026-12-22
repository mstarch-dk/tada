#!/usr/bin/env bash
# Run a command of `tada eval` with the addresses and local credentials of the
# compose stack, after building the environments that the suite needs. The stack
# must run: make dev-app-up.
# Usage: dev/evals/run.sh run|check [flags] <directory of the suite>   (normally: make eval ARGS="...")
set -euo pipefail
if (($# < 2)); then
  echo 'usage: make eval ARGS="run -reviewer gates evals/stockroom"' >&2
  exit 2
fi
command=$1
shift
suite=$(realpath "${!#}") # the last argument
root=$(realpath "$(dirname "$0")/../..")
flags=("${@:1:$#-1}")
cd "$root"

source dev/schema/database-urls.sh
database_urls "${POSTGRES:-localhost:5432}"
export S3_ENDPOINT=${S3_ENDPOINT:-http://localhost:9000}
export S3_ACCESS_KEY=${S3_ACCESS_KEY:-tada} S3_SECRET_KEY=${S3_SECRET_KEY:-tada-minio}
export RUN_TOKEN_KEY=${RUN_TOKEN_KEY:-$PWD/dev/.run-token/private.pem}

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
dev/fixtures/build.sh "$work/fixtures" >/dev/null
SANDBOX_FORWARDER_IMAGE=${SANDBOX_FORWARDER_IMAGE:-$(docker build --quiet --file deploy/Dockerfile .)}
export SANDBOX_FORWARDER_IMAGE SANDBOX_NAMESPACE=eval-$$ SANDBOX_NETWORK=${SANDBOX_NETWORK:-tada_default}
export SANDBOX_RUNTIME=${SANDBOX_RUNTIME:-runc}
if [[ $SANDBOX_RUNTIME == runc ]]; then export SANDBOX_ALLOW_WITHOUT_GVISOR=true; fi
# Only this one, so no sandbox here reaches a git host or the package mirror.
export SANDBOX_SERVICES=${SANDBOX_SERVICES:-model-gateway:8081=model-gateway:8080}

go build -ldflags "-X main.version=$(git describe --always --dirty)" -o "$work/tada" ./cmd/tada
missing=$("$work/tada" eval snapshots -fixtures "$work/fixtures" "$suite")
if [[ -n $missing ]]; then
  # With the agent, as dev/environment/snapshot.sh: a run could use the snapshot too.
  docker build --quiet --file images/agent/Dockerfile --tag tada-agent:dev . >/dev/null
  while read -r name commit; do
    SANDBOX_IMAGE=$SANDBOX_FORWARDER_IMAGE SANDBOX_NAMESPACE=env-builder \
      go run ./cmd/env-builder build -agent tada-agent:dev -fixtures "$work/fixtures" -commit "$commit" "$name" </dev/null
  done <<<"$missing"
fi
"$work/tada" eval "$command" -fixtures "$work/fixtures" "${flags[@]}" "$suite"
