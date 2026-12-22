#!/usr/bin/env bash
# Make the key pair for run tokens in the local stack, if there is none yet.
# orchestrator-worker signs with the private key, and model-gateway and
# mcp-gateway check with the public one. docs/runbooks/change-run-token-key.md
# says how to change them. It also makes the keys that agentgateway shows to
# mcp-gateway and to the MCP server for tests.
# Usage: dev/run-token-keys.sh   (make dev-app-up and make kind-app run it)
set -euo pipefail
cd "$(dirname "$0")"

umask 077
mkdir -p .run-token
cd .run-token
if [[ ! -s private.pem ]]; then
  openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out private.pem 2>/dev/null
  rm -f public.pem
fi
# An existing file can have a second key, while the key is being changed.
[[ -s public.pem ]] || openssl pkey -in private.pem -pubout -out public.pem

cd ..
mkdir -p .mcp-keys
# agentgateway runs as another user in its container, so everybody may read them.
chmod 755 .mcp-keys
for name in hook fixture; do
  [[ -s .mcp-keys/$name.key ]] || openssl rand -hex 32 >.mcp-keys/$name.key
  chmod 644 .mcp-keys/$name.key
done
