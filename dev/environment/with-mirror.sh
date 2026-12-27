#!/usr/bin/env bash
# Run a command with what env-builder needs: a throwaway package mirror, the
# image with the forwarder, and the fixtures as repositories in $FIXTURES. The
# local stack is not touched. Needs Docker and the internet.
# Usage: dev/environment/with-mirror.sh <command...>
set -euo pipefail
# Takes one of the places for test suites on this machine; a script inside another one shares its place.
[[ " ${TADA_LOCKS-} " == *" suite "* ]] || exec "$(dirname "${BASH_SOURCE[0]}")/../lock.sh" suite "$0" "$@"
cd "$(dirname "$0")/../.."
dev/staging/remove-dead.sh || echo "$0: could not look for the stacks of killed suites" >&2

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
# For the gate that asks about packages, from this machine.
PACKAGE_MIRROR=$(docker inspect --format '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$(compose ps -q package-mirror)"):8080
export PACKAGE_MIRROR SANDBOX_IMAGE SANDBOX_NETWORK=${project}_default SANDBOX_NAMESPACE=env-$$ FIXTURES=$work/fixtures
"$@"
