#!/usr/bin/env bash
# Make the key pair for run tokens in the local stack, if there is none yet.
# orchestrator-worker signs with the private key, and model-gateway checks with
# the public one. docs/runbooks/change-run-token-key.md says how to change them.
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
