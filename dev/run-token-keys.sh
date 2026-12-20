#!/usr/bin/env bash
# Make the key pair for run tokens in the local stack, if there is none yet. The
# public key goes to model-gateway. Until orchestrator-worker signs run tokens
# (TASK-10), only the end-to-end test uses the private key.
# Usage: dev/run-token-keys.sh   (make dev-app-up and make kind-app run it)
set -euo pipefail
cd "$(dirname "$0")"

umask 077
mkdir -p .run-token
cd .run-token
[[ -s private.pem ]] || openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out private.pem 2>/dev/null
openssl pkey -in private.pem -pubout -out public.pem
