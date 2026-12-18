#!/usr/bin/env bash
# ./run.sh <gateway> [parts]: fresh sample servers, the gateway, then the matrix. ./run.sh down removes everything.
# Nothing is published to the host, and the network has no way out to the internet.
set -euo pipefail
cd "$(dirname "$0")"
L=(--label mcpeval); N=(--network mcpeval)
down() { docker rm -f $(docker ps -aq --filter label=mcpeval) >/dev/null 2>&1 || true; }
[ "${1:-}" = down ] && { down; docker volume rm -f mcpeval-keys mcpeval-state >/dev/null; docker network rm mcpeval >/dev/null; exit; }
gw=$1; shift
docker network inspect mcpeval >/dev/null 2>&1 || docker network create --internal mcpeval >/dev/null
down
docker volume inspect mcpeval-keys >/dev/null 2>&1 || { docker volume create mcpeval-keys >/dev/null
  docker run --rm -v mcpeval-keys:/keys mcpeval python mcp.py keys; }
srv() { docker run -d "${L[@]}" "${N[@]}" --name "mcpeval-$1" --network-alias "$1" -m 128m \
  -v mcpeval-keys:/keys:ro -e NAME="$1" "${@:2}" mcpeval python server.py >/dev/null; }
srv issuer -e ISSUER=http://issuer:8000
srv tickets -e API_KEY=tickets-key-canary
srv notes -e API_KEY=notes-key-canary
. "$gw/start.sh"          # starts container(s) labelled mcpeval, the main one named mcpeval-gw
docker ps -q --filter name=mcpeval-gw | grep -q . || { docker logs mcpeval-gw 2>&1 | tail -3; exit 1; }
probe() { docker run --rm "${L[@]}" "${N[@]}" -v mcpeval-keys:/keys:ro -v "$PWD/$gw:/cfg:ro" -v "$PWD/probe.py:/app/probe.py:ro" \
  -v "$PWD/mcp.py:/app/mcp.py:ro" ${STATE:-} -e PYTHONPATH=/app mcpeval python probe.py /cfg/gw.py "$@"; }
probe "$@"
docker stats --no-stream --format 'footprint  {{.Name}} {{.MemUsage}} cpu {{.CPUPerc}}' mcpeval-gw
