#!/usr/bin/env bash
# Run npm or a program of web/ in the pinned Node image, so that nobody has to
# install Node, and a package cannot reach more than this directory.
# Usage: web/node.sh npm ci   (the make targets do this)
#        NETWORK=host web/node.sh ...   for the development server, which people
#        reach and which reaches api, both on localhost
set -euo pipefail
cd "$(dirname "$0")"

image=$(sed -n 's/^FROM \(node:[^ ]*\) AS web$/\1/p' ../deploy/Dockerfile)
[[ -n $image ]] || { echo "$0: no node image in deploy/Dockerfile" >&2; exit 1; }

# The cache of npm is only for speed: package-lock.json has the hash of each package.
cache=$HOME/.cache/tada/npm
mkdir -p "$cache"
exec docker run --rm --interactive --init --user "$(id -u):$(id -g)" --cap-drop ALL --security-opt no-new-privileges \
  ${NETWORK:+--network "$NETWORK"} --env HOME=/tmp --env npm_config_cache=/npm-cache \
  --volume "$cache:/npm-cache" --volume "$PWD:/web" --workdir /web "$image" "$@"
