#!/usr/bin/env bash
# Make the certificates for Temporal in the local stack, in .temporal-tls/. The
# list has every service that may use Temporal; nothing else gets in.
# Usage: dev/temporal-certs.sh   (make dev-up and make kind-deps run it)
set -euo pipefail
cd "$(dirname "$0")"
rm -rf .temporal-tls/api # of before ADR-0049, when api could use Temporal
exec ../deploy/temporal-certs.sh .temporal-tls orchestrator-worker temporal-namespace temporal-ui
