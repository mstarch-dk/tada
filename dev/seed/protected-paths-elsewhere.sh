#!/usr/bin/env bash
# Run protected-paths-test.sh on a Forgejo that has no seed, such as that of the
# pilot. Everything happens in a new organisation, with a new administrator and
# a new agent that exist only for the test. All three are removed afterwards.
# Nothing that was there before is changed.
# Usage: SEED_FORGEJO_URL=http://... SEED_EXEC=<program> dev/seed/protected-paths-elsewhere.sh
#   SEED_EXEC gets "forgejo" and a command, and runs it in Forgejo's container,
#   as the user git. The Forgejo must have the user tada-bot.
#   SEED_TADA_PATHS=1 tries the longer list of tada's own repository.
set -euo pipefail
: "${SEED_FORGEJO_URL:?the address of the Forgejo}" "${SEED_EXEC:?a program that runs a command in its container}"

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
id=$(od -An -N4 -tx1 /dev/urandom | tr -d ' \n')
export SEED_ORG=paths-test-$id SEED_ADMIN=paths-test-admin-$id SEED_AGENT=paths-test-agent-$id STAGING_ONLY=1
SEED_ADMIN_PASSWORD=$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')
export SEED_ADMIN_PASSWORD
# shellcheck source=dev/seed/lib.sh
source "$ROOT/dev/seed/lib.sh"
export SEED_ENV_FILE=$work/env

remove() {
  local left=0
  as_admin
  request DELETE "/repos/$ORG/go-stockroom"
  request DELETE "/orgs/$ORG"
  request DELETE "/admin/users/$AGENT?purge=true"
  # An administrator cannot remove itself with the API.
  in_forgejo forgejo admin user delete --username "$ADMIN" --purge </dev/null >"$work/log" 2>&1 || left=1
  in_forgejo forgejo admin user list </dev/null | grep -F "$id" && left=1
  rm -rf "$work"
  ((left == 0)) || { echo "remove the users and the organisation with $id in their name by hand" >&2; exit 1; }
}

use forgejo
in_forgejo forgejo admin user create --admin --username "$ADMIN" --password "$ADMIN_PASSWORD" \
  --email "$ADMIN@example.com" --must-change-password=false </dev/null >"$work/log" 2>&1 || die "cannot create $ADMIN"
trap remove EXIT
exists "/users/$BOT" || die "there is no user $BOT"

# The agent, whose token is all that the test uses to change something.
api POST /admin/users "$(jq -n --arg name "$AGENT" --arg password "$ADMIN_PASSWORD-agent" \
  '{username: $name, email: "\($name)@example.com", $password, must_change_password: false}')"
api POST "/users/$AGENT/tokens" '{"name": "test", "scopes": ["write:repository", "read:user"]}'
(umask 077 && echo "FORGEJO_AGENT_TOKEN=$(jq -r .sha1 <<<"$BODY")" >"$SEED_ENV_FILE")

api POST /orgs "$(jq -n --arg username "$ORG" '{$username, visibility: "private"}')"
"$ROOT/dev/fixtures/build.sh" "$work/repos" go-stockroom >/dev/null
seed_repo go-stockroom
# The rights that seed.sh gives to an agent.
api POST "/orgs/$ORG/teams" '{"name": "agents", "includes_all_repositories": true, "units_map": {"repo.code": "write"}}'
api PUT "/teams/$(jq -r .id <<<"$BODY")/members/$AGENT"
protect_staging go-stockroom
"$ROOT/dev/seed/protected-paths-test.sh"
