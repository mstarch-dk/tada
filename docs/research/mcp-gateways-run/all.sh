#!/usr/bin/env bash
# Runs every gateway and writes out/. About 12 minutes.
cd "$(dirname "$0")"
keep() { docker logs mcpeval-gw 2>&1 | grep -E "$1" | head -"${2:-3}" | cut -c1-1500; }
py() { docker run --rm --label mcpeval --network mcpeval -v mcpeval-keys:/keys:ro ${STATE:-} -v "$PWD/$1:/cfg:ro" -v "$PWD:/run-dir:ro" -e PYTHONPATH=/app mcpeval python "$2" "${@:3}"; }
{ ./run.sh agentgateway; echo "--- audit"; keep 'method.name=tools/call' 3; } > out/agentgateway.txt 2>&1
CONFIG=open.yaml ./run.sh agentgateway auth > out/agentgateway-open.txt 2>&1
CONFIG=pinned.yaml ./run.sh agentgateway tools pinning limits > out/agentgateway-pinned.txt 2>&1
{ CONFIG=hook.yaml ./run.sh agentgateway tools pinning limits; echo "--- policy log"; docker logs mcpeval-policy 2>&1 | head -12; docker logs mcpeval-policy 2>&1 | grep blocked
  docker stop -t 1 mcpeval-policy >/dev/null; py agentgateway /cfg/down.py; } > out/agentgateway-hook.txt 2>&1
{ ./run.sh vmcp; echo "--- audit"; keep '"mcp_tool_call"' 3; ./run.sh vmcp auth >/dev/null; py vmcp /run-dir/wait.py /cfg/gw.py; } > out/vmcp.txt 2>&1
{ CONFIG=noauth.yaml ./run.sh vmcp auth; } > out/vmcp-noauth.txt 2>&1
{ TOKEN= ./run.sh docker auth; keep 'Bearer|_KEY' 4; ./run.sh docker tools expiry secret limits pinning; echo "--- audit"; keep 'alling tool' 3; } > out/docker.txt 2>&1
export STATE="-v mcpeval-state:/state:ro"
{ PLUGINS=true ./run.sh contextforge; echo "--- other endpoints, token of run-b"; py contextforge /cfg/bypass.py; } > out/contextforge.txt 2>&1
