#!/usr/bin/env bash
# Run a command next to two throwaway Forgejos and a Postgres. They come from
# the same compose file and seed as the local stack, so versions, settings and
# branch rules are the same. The local stack is not touched and does not have
# to run.
# Usage: dev/staging/with-forgejos.sh command...
# Sets for the command: what dev/schema/database-urls.sh exports, and what `make dev-seed` writes.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."

# Every command below must name this project. Without it, compose would take the
# name in compose.yaml, which is the local stack.
project=tada-staging-test-$$
stack() {
  docker compose --project-name "$project" --file dev/compose/compose.yaml \
    --file dev/staging/compose.override.yaml --profile core "$@"
}
work=$(mktemp -d)
trap 'stack down --volumes --timeout 1 >/dev/null 2>&1; rm -rf "$work"' EXIT

stack up --detach --wait --wait-timeout 180 forgejo github-standin >"$work/log" 2>&1 ||
  { cat "$work/log" >&2; stack logs --tail 50 >&2; echo "$0: the Forgejos did not start" >&2; exit 1; }

# seed.sh calls this to run a command in the container of an instance.
cat >"$work/exec" <<'SCRIPT'
#!/usr/bin/env bash
instance=$1
shift
exec docker exec "$TADA_TEST_PROJECT-$instance-1" "$@"
SCRIPT
chmod +x "$work/exec"

address=http://$(stack port forgejo 3000)
standin=http://$(stack port github-standin 3000)
TADA_TEST_PROJECT=$project SEED_EXEC=$work/exec SEED_ENV_FILE=$work/env \
  SEED_FORGEJO_URL=$address SEED_GITHUB_STANDIN_URL=$standin dev/seed/seed.sh >"$work/log" 2>&1 ||
  { cat "$work/log" >&2; exit 1; }

set -a
# shellcheck source=/dev/null
source "$work/env"
set +a
source dev/schema/database-urls.sh
database_urls "$(stack port postgres 5432)"
"$@"
