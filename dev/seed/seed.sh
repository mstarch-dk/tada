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

random_hex() { od -An -N32 -tx1 /dev/urandom | tr -d ' \n'; }

# The first user cannot come from the API, which needs a user to log in.
seed_admin() {
  request GET /user
  [[ $STATUS != 200 ]] || return 0
  docker compose -f "$ROOT/dev/compose/compose.yaml" exec -T "$INSTANCE" \
    forgejo admin user create --admin --username "$ADMIN" --password "$ADMIN_PASSWORD" \
    --email "$ADMIN@example.com" --must-change-password=false </dev/null >"$work/log" 2>&1 ||
    die "$INSTANCE: cannot log in as $ADMIN or create it: $(<"$work/log")"
  echo "  created admin $ADMIN"
}

# The bot only uses its token, so nobody needs to know its password.
seed_bot() {
  ! exists "/users/$BOT" || return 0
  api POST /admin/users "$(jq -n --arg name "$BOT" --arg password "$(random_hex)" '{
    username: $name, email: "\($name)@example.com", password: $password,
    must_change_password: false}')"
  echo "  created user $BOT"
}

# seed_token <user> <variable> <scopes as json>
seed_token() {
  ! token_works "$(env_get "$2")" "$1" || return 0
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
  # Write access to every repository, but no administration: the bot must not be
  # able to change the branch protection that limits it.
  api GET "/orgs/$ORG/teams"
  local id
  id=$(jq -r '.[] | select(.name == "services") | .id' <<<"$BODY")
  if [[ -z $id ]]; then
    api POST "/orgs/$ORG/teams" '{"name": "services",
      "includes_all_repositories": true,
      "units_map": {"repo.code": "write", "repo.issues": "write", "repo.pulls": "write", "repo.actions": "read"}}'
    id=$(jq -r .id <<<"$BODY")
    echo '  created team services'
  fi
  api PUT "/teams/$id/members/$BOT"
}

# push <repo> <branch>
push() {
  local basic
  basic=$(printf %s "$ADMIN:$ADMIN_PASSWORD" | base64)
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_COUNT=1 \
    GIT_CONFIG_KEY_0=http.extraHeader GIT_CONFIG_VALUE_0="Authorization: Basic $basic" \
    git -C "$work/repos/$1" push --quiet "$URL/$ORG/$1.git" "refs/heads/$2:refs/heads/$2" \
    2>"$work/log" || die "$INSTANCE: cannot push $1 $2: $(<"$work/log")"
}

seed_repo() {
  local repo=$1 branch branches=main
  if ! exists "/repos/$ORG/$repo"; then
    api POST "/orgs/$ORG/repos" "$(jq -n --arg name "$repo" '{$name, private: true, default_branch: "main"}')"
    echo "  created repository $ORG/$repo"
  fi
  # Agent branches live on staging; the product has only what was promoted.
  # main goes first, because Forgejo makes the first branch the default.
  if [[ $LAYER == staging ]]; then
    branches+=" $(git -C "$work/repos/$repo" for-each-ref --format='%(refname:short)' refs/heads | grep -vx main || true)"
  fi
  for branch in $branches; do
    if ! exists "/repos/$ORG/$repo/branches/$(jq -rn --arg b "$branch" '$b | @uri')"; then
      push "$repo" "$branch"
      echo "  pushed $ORG/$repo $branch"
    fi
  done
}

# No required status checks yet: without an Actions runner they never report,
# and nothing could be merged.
seed_protection() {
  if ! exists "/repos/$ORG/$1/branch_protections/main"; then
    api POST "/repos/$ORG/$1/branch_protections" '{"rule_name": "main", "enable_push": false,
      "required_approvals": 1, "block_on_rejected_reviews": true, "dismiss_stale_approvals": true}'
    echo "  protected main of $ORG/$1"
  fi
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

"$ROOT/dev/fixtures/build.sh" "$work/repos" >/dev/null

for instance in forgejo github-standin; do
  use "$instance"
  echo "$instance ($LAYER, $URL)"
  seed_admin
  seed_bot
  env_set "${PREFIX}_URL" "$URL"
  seed_token "$ADMIN" "${PREFIX}_ADMIN_TOKEN" '["all"]'
  seed_token "$BOT" "${PREFIX}_BOT_TOKEN" '["write:repository", "write:issue", "read:organization", "read:user"]'
  seed_org
  for dir in "$work"/repos/*/; do
    repo=$(basename "$dir")
    seed_repo "$repo"
    if [[ $LAYER == product ]]; then seed_protection "$repo"; fi
  done
  seed_webhook
done
echo "Seeded. Tokens and webhook secrets are in ${ENV_FILE#"$ROOT/"}."
