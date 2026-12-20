#!/usr/bin/env bash
# Run a command with what env-builder needs: a throwaway package mirror, the
# image with the forwarder, and the fixtures as repositories in $FIXTURES. The
# local stack is not touched. Needs Docker and the internet.
# Usage: dev/environment/with-mirror.sh <command...>
set -euo pipefail
cd "$(dirname "$0")/../.."

project=tada-environment-$$
work=$(mktemp -d)
compose() { docker compose --project-name "$project" --file dev/compose/compose.yaml --profile core "$@"; }
cleanup() {
  compose down --volumes >/dev/null 2>&1 || echo "could not remove the containers of $project" >&2
  rm -rf "$work"
}
trap cleanup EXIT

SANDBOX_IMAGE=$(docker build --quiet --file deploy/Dockerfile .)
compose up --quiet-pull --detach --wait package-mirror >/dev/null 2>&1
dev/fixtures/build.sh "$work/fixtures" >/dev/null
export SANDBOX_IMAGE SANDBOX_NETWORK=${project}_default SANDBOX_NAMESPACE=env-$$ FIXTURES=$work/fixtures
"$@"
