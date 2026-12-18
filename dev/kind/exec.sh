#!/usr/bin/env bash
# Run a command in the pod of a service in the cluster; SEED_EXEC for dev/seed.
# Usage: dev/kind/exec.sh <service> <command...>
set -euo pipefail
source "$(dirname "$0")/lib.sh"
service=$1
shift
kubectl --namespace "$DEPS_NAMESPACE" exec "service/$service" -- "$@"
