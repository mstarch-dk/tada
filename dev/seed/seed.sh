#!/usr/bin/env bash
# Give both local Forgejos their users, tokens, repositories and webhooks.
# Creates what is missing and never overwrites a branch, so it can be repeated.
# Usage: dev/seed/seed.sh   (normally run as: make dev-seed)
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
# shellcheck source=dev/seed/lib.sh
source "$ROOT/dev/seed/lib.sh"

# env_set <name> <value> : replace the value in ENV_FILE
env_set() {
  (
    umask 077
    {
      echo '# Written by make dev-seed; changes are lost.'
      if [[ -f $ENV_FILE ]]; then grep -v -e '^#' -e "^$1=" "$ENV_FILE" || true; fi
      echo "$1=$2"
    } >"$ENV_FILE.new"
    mv "$ENV_FILE.new" "$ENV_FILE"
  )
}

# On staging the token is that of orchestrator-worker, which works on branches. On
# the product it plays the access of `integrations`, which also answers issues.
declare -A BOT_SCOPES=(
  [staging]='["write:repository", "read:user"]'
  [product]='["write:repository", "write:issue", "read:organization", "read:user"]'
)

random_hex() { od -An -N32 -tx1 /dev/urandom | tr -d ' \n'; }

# The first user cannot come from the API, which needs a user to log in.
seed_admin() {
  request GET /user
  [[ $STATUS != 200 ]] || return 0
  in_forgejo forgejo admin user create --admin --username "$ADMIN" --password "$ADMIN_PASSWORD" \
    --email "$ADMIN@example.com" --must-change-password=false </dev/null >"$work/log" 2>&1 ||
    die "$INSTANCE: cannot log in as $ADMIN or create it: $(<"$work/log")"
  echo "  created admin $ADMIN"
}

# seed_user <name>
# Services only use their token, so nobody needs to know the password.
seed_user() {
  ! exists "/users/$1" || return 0
  api POST /admin/users "$(jq -n --arg name "$1" --arg password "$(random_hex)" '{
    username: $name, email: "\($name)@example.com", password: $password,
    must_change_password: false}')"
  echo "  created user $1"
}

# seed_token <user> <variable> <scopes as json>
seed_token() {
  if token_works "$(env_get "$2")" "$1"; then
    api GET "/users/$1/tokens"
    ! jq -e --arg name "$TOKEN_NAME" --argjson scopes "$3" \
      'any(.name == $name and (.scopes | sort) == ($scopes | sort))' <<<"$BODY" >/dev/null || return 0
  fi
  # A token can only be read when it is created, so a lost one is replaced.
  request DELETE "/users/$1/tokens/$TOKEN_NAME"
  [[ $STATUS == 204 || $STATUS == 404 ]] || die "$INSTANCE: cannot delete the old token of $1: $BODY"
  api POST "/users/$1/tokens" "$(jq -n --arg name "$TOKEN_NAME" --argjson scopes "$3" '$ARGS.named')"
  env_set "$2" "$(jq -r .sha1 <<<"$BODY")"
  echo "  created token for $1"
}

seed_org() {
  if ! exists "/orgs/$ORG"; then
    api POST /orgs "$(jq -n --arg username "$ORG" '{$username, visibility: "private"}')"
    echo "  created organisation $ORG"
  fi
}

# seed_team <name> <member> <rights as json>
# Write access to every repository, but no administration: a service must not be
# able to change the branch protection that limits it.
seed_team() {
  local id
  api GET "/orgs/$ORG/teams"
  id=$(jq -r --arg name "$1" '.[] | select(.name == $name) | .id' <<<"$BODY")
  if [[ -z $id ]]; then
    api POST "/orgs/$ORG/teams" "$(jq -n --arg name "$1" --argjson units_map "$3" \
      '{$name, includes_all_repositories: true, $units_map}')"
    id=$(jq -r .id <<<"$BODY")
    echo "  created team $1"
  fi
  api PUT "/teams/$id/members/$2"
}

# One webhook on the organisation covers all its repositories, also later ones.
# No service listens on this address yet (port from dev/doctor/ports.go).
seed_webhook() {
  local url=http://integrations:8083/webhooks/$LAYER variable=${PREFIX}_WEBHOOK_SECRET secret id
  secret=$(env_get "$variable")
  api GET "/orgs/$ORG/hooks"
  id=$(jq -r --arg url "$url" '.[] | select(.config.url == $url) | .id' <<<"$BODY")
  if [[ -n $id ]]; then
    [[ -z $secret ]] || return 0
    # Forgejo does not show the secret, so a lost one means a new webhook.
    api DELETE "/orgs/$ORG/hooks/$id"
  fi
  if [[ -z $secret ]]; then
    secret=$(random_hex)
    env_set "$variable" "$secret"
  fi
  api POST "/orgs/$ORG/hooks" "$(jq -n --arg url "$url" --arg secret "$secret" '{
    type: "forgejo", active: true, config: {$url, $secret, content_type: "json"},
    events: ["create", "delete", "push", "issues", "issue_comment", "pull_request",
      "pull_request_comment", "pull_request_sync", "pull_request_review_approved",
      "pull_request_review_rejected", "pull_request_review_comment",
      "action_run_failure", "action_run_recover", "action_run_success"]}')"
  echo "  created webhook to $url"
}

# The repository with the definitions, only on staging: they never reach GitHub.
seed_definitions() {
  local ORG=$DEFINITIONS_ORG REPOS=$work/definitions
  seed_org
  seed_repo "$DEFINITIONS"
  protect_definitions
  if ! exists "/repos/$ORG/$DEFINITIONS/tags/v1"; then
    push "$DEFINITIONS" refs/tags/v1
    echo "  signed version 1 of the definitions"
  fi
  release_definitions
  # Who may sign, for orchestrator-worker. Only the public key.
  mkdir -p "$ROOT/dev/.definitions"
  echo "local 1- $(<"$DEFINITIONS_KEY.pub")" >"$ROOT/dev/.definitions/signers"
}

"$ROOT/dev/fixtures/build.sh" "$work/repos" >/dev/null
build_definitions "$work/definitions"

for instance in forgejo github-standin; do
  use "$instance"
  echo "$instance ($LAYER, $URL)"
  seed_admin
  seed_user "$BOT"
  env_set "${PREFIX}_URL" "$URL"
  seed_token "$ADMIN" "${PREFIX}_ADMIN_TOKEN" '["all"]'
  seed_token "$BOT" "${PREFIX}_BOT_TOKEN" "${BOT_SCOPES[$LAYER]}"
  seed_org
  seed_team services "$BOT" '{"repo.code": "write", "repo.issues": "write", "repo.pulls": "write", "repo.actions": "read"}'
  if [[ $LAYER == staging ]]; then
    seed_user "$AGENT"
    seed_token "$AGENT" "${PREFIX}_AGENT_TOKEN" '["write:repository", "read:user"]'
    seed_team agents "$AGENT" '{"repo.code": "write"}'
    seed_user "$RUN_ADMIN"
    api PATCH "/admin/users/$RUN_ADMIN" '{"admin": true}'
    seed_token "$RUN_ADMIN" "${PREFIX}_RUN_ADMIN_TOKEN" '["write:admin", "write:repository", "write:issue", "read:user"]'
    seed_definitions
  fi
  for dir in "$work"/repos/*/; do
    repo=$(basename "$dir")
    seed_repo "$repo"
    "protect_$LAYER" "$repo"
  done
  seed_webhook
done
echo "Seeded. Tokens and webhook secrets are in ${ENV_FILE#"$ROOT/"}."
