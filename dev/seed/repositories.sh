#!/usr/bin/env bash
# Tell tada about the repositories that seed.sh made. Needs a migrated database.
# Usage: dev/seed/repositories.sh   (make dev-app-up and make kind-app run it)
# SEED_EXEC is as in lib.sh.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
run=(docker compose -f dev/compose/compose.yaml exec -T)
[[ -z ${SEED_EXEC-} ]] || run=("$SEED_EXEC")
"${run[@]}" postgres psql --username tada --dbname tada --quiet --set ON_ERROR_STOP=1 --command "$(<dev/seed/repositories.sql)"
