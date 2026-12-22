#!/usr/bin/env bash
# Read the state of both local Forgejos through their API and compare it with
# what a fresh seed gives: expected.json, and the commits of dev/fixtures.
# It fails when something is missing and also when something was added.
# Usage: dev/seed/check.sh [--print]   (normally run as: make dev-seed-check)
#   --print  show the state instead, without commits and file patterns, in the format of expected.json
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
# shellcheck source=dev/seed/lib.sh
source "$ROOT/dev/seed/lib.sh"

# get <path> <jq filter> : the filtered answer
get() {
  api GET "$1"
  jq -c "$2" <<<"$BODY"
}

# branches : read "branch commit" lines, print them as a json object
branches() { jq -Rnc '[inputs | split(" ") | {(.[0]): .[1]}] | add // {}'; }

repo_state() {
  local info rules tags heads
  info=$(get "/repos/$1" '{full_name, private, default_branch}')
  rules=$(get "/repos/$1/branch_protections" 'map({rule_name, enable_push, push_whitelist_usernames,
    merge_whitelist_usernames, required_approvals, approvals_whitelist_username, block_on_rejected_reviews,
    dismiss_stale_approvals, require_signed_commits, apply_to_admins, protected_file_patterns}
    | .push_whitelist_usernames |= sort)')
  tags=$(get "/repos/$1/tag_protections" 'map({name_pattern, whitelist_usernames: (.whitelist_usernames | sort)})')
  heads=$(get "/repos/$1/branches?limit=50" 'map({(.name): .commit.id}) | add // {}')
  jq -nc --argjson info "$info" --argjson rules "$rules" --argjson tags "$tags" --argjson heads "$heads" \
    '$info + {protection: $rules, tag_protection: $tags, branches: $heads}'
}

team_state() {
  local info members
  info=$(get "/teams/$1" '{name, permission, includes_all_repositories,
    units_map: (.units_map | with_entries(select(.value != "none")))}')
  members=$(get "/teams/$1/members" 'map(.login) | sort')
  jq -nc --argjson info "$info" --argjson members "$members" '$info + {members: $members}'
}

state() {
  local users orgs teams repos hooks tokens names logins=() user name id
  users=$(get '/admin/users?limit=50' 'map({login, is_admin}) | sort_by(.login)')
  orgs=$(get '/admin/orgs?limit=50' 'map(.username) | sort')
  hooks=$(get "/orgs/$ORG/hooks" 'map({type, active, url: .config.url,
    content_type: .config.content_type, events: (.events | sort)}) | sort_by(.url)')

  names=$(get "/orgs/$ORG/teams" '.[].id')
  teams=$(for id in $names; do team_state "$id"; done | jq -sc 'sort_by(.name)')
  names=$(get '/repos/search?limit=50' '.data[].full_name' | tr -d '"')
  repos=$(for name in $names; do repo_state "$name"; done | jq -sc 'sort_by(.full_name)')
  tokens=$(for user in $(jq -r '.[].login' <<<"$users"); do
    get "/users/$user/tokens" "map({user: \"$user\", name, scopes: (.scopes | sort)})"
  done | jq -sc add)

  # Who the tokens in ENV_FILE belong to; null when a token does not work.
  for name in ADMIN BOT AGENT RUN_ADMIN; do
    as_token "$(env_get "${PREFIX}_${name}_TOKEN")"
    request GET /user
    logins+=("$(jq -c '.login // null' <<<"$BODY")")
    as_admin
  done

  jq -n --argjson users "$users" --argjson orgs "$orgs" --argjson teams "$teams" \
    --argjson repos "$repos" --argjson hooks "$hooks" --argjson tokens "$tokens" \
    --argjson admin "${logins[0]}" --argjson bot "${logins[1]}" --argjson agent "${logins[2]}" \
    --argjson run_admin "${logins[3]}" \
    '{$users, $orgs, $teams, $repos, $hooks, $tokens, env_file: {$admin, $bot, $agent, $run_admin}}'
}

for instance in forgejo github-standin; do
  use "$instance"
  state >"$work/$instance.json"
done
jq -n --slurpfile staging "$work/forgejo.json" --slurpfile product "$work/github-standin.json" \
  '{staging: $staging[0], product: $product[0]}' >"$work/state.json"

if [[ ${1-} == --print ]]; then
  jq 'del(.[].repos[] | .branches, .protection[].protected_file_patterns)' "$work/state.json"
  exit
fi

# expected.json has no commits and file patterns, because those follow from
# dev/fixtures and definitions/protected-paths.
"$ROOT/dev/fixtures/build.sh" "$work/repos" >/dev/null
for dir in "$work"/repos/*/; do
  git -C "$dir" for-each-ref --format='%(refname:short) %(objectname)' refs/heads | branches |
    jq -c --arg repo "$ORG/$(basename "$dir")" '{($repo): .}'
done | jq -s add >"$work/branches.json"
build_definitions "$work/definitions"
git -C "$work/definitions/$DEFINITIONS" for-each-ref --format='%(refname:short) %(objectname)' refs/heads | branches |
  jq --arg repo "$DEFINITIONS_ORG/$DEFINITIONS" --slurpfile built "$work/branches.json" '$built[0] + {($repo): .}' >"$work/all.json"
mv "$work/all.json" "$work/branches.json"
jq --slurpfile built "$work/branches.json" --arg files "$(protected_patterns)" '
  .staging.repos[] |= . + {branches: $built[0][.full_name]}
  | .product.repos[] |= . + {branches: ($built[0][.full_name] | {main})}
  | .staging.repos[].protection[].protected_file_patterns = ""
  | .product.repos[].protection[].protected_file_patterns = $files' \
  "$ROOT/dev/seed/expected.json" >"$work/expected.json"

if ! diff --unified --label expected --label actual \
  <(jq -S . "$work/expected.json") <(jq -S . "$work/state.json"); then
  die 'the Forgejos differ from a fresh seed'
fi
echo 'Both Forgejos are in the freshly seeded state.'
