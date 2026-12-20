#!/usr/bin/env bash
# Make the certificates for Temporal in the local stack, in .temporal-tls/. The
# list has every service that may use Temporal; nothing else gets in.
# Usage: dev/temporal-certs.sh   (make dev-up and make kind-deps run it)
set -euo pipefail
cd "$(dirname "$0")"
exec ../deploy/temporal-certs.sh .temporal-tls api orchestrator-worker temporal-namespace temporal-ui
