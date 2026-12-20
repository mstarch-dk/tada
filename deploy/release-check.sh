#!/usr/bin/env bash
# Check that an image of tada can be released: it must not contain the
# development login (ADR-0019). Every image needs this before it runs outside
# development. An image that fails has been built with the tag devauth.
# Usage: deploy/release-check.sh <image>   (normally run as: make release-check)
set -euo pipefail
image=${1:?usage: $0 <image>}

fail() {
  echo "$0: $image must not be released: $*" >&2
  exit 1
}

dir=$(mktemp -d)
container=$(docker create "$image" api)
trap 'docker rm --force "$container" >/dev/null; rm -rf "$dir"' EXIT
docker cp --quiet "$container:/usr/local/bin" "$dir"

count=0
for binary in "$dir"/bin/*; do
  info=$("${GO:-go}" version -m "$binary") || fail "$(basename "$binary") has no build information"
  grep -qE '^\s+path\s+tada/cmd/' <<<"$info" || fail "$(basename "$binary") is not from tada"
  if tags=$(grep -E '^\s+build\s+-tags=' <<<"$info"); then
    fail "$(basename "$binary") was built with${tags#*build}"
  fi
  count=$((count + 1))
done
[[ -x $dir/bin/api ]] || fail "it has no api"

# refuses <expected error> <variable>... : api must exit with this error
refuses() {
  local expected=$1 output code=0
  shift
  output=$(timeout 30 docker run --rm --network none "${@/#/--env=}" "$image" api 2>&1) || code=$?
  ((code != 0 && code != 124)) || fail "api starts with: ${*:-no settings}"
  [[ $output == *"$expected"* ]] || fail "api ends for another reason with ${*:-no settings}: $output"
}
refuses 'AUTH is "dev", which this build does not know' AUTH=dev ENVIRONMENT=dev
refuses 'AUTH is not set'
echo "ok    $image: $count binaries without build tags; api refuses the development login"
