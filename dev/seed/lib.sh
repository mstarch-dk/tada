# Shared by the scripts in this directory; not run by itself.
# shellcheck shell=bash
# shellcheck disable=SC2034 # the variables are used by those scripts

# The same organisation name on both instances, so a staging repository has the
# same full name as the product repository it belongs to.
# dev/seed/protected-paths-elsewhere.sh sets the variables that begin with SEED_.
ORG=${SEED_ORG:-acme}
ADMIN=${SEED_ADMIN:-tada-admin}
ADMIN_PASSWORD=${SEED_ADMIN_PASSWORD:-tada-admin} # local development only, like the logins in compose.yaml
BOT=tada-bot # tada's own services
# Agents in a sandbox. Only on staging, because they never reach GitHub.
AGENT=${SEED_AGENT:-tada-agent}
# Makes and ends the users of runs (internal/runcreds). An administrator, so that
# only orchestrator-worker has its token. Only on staging, like the runs.
RUN_ADMIN=tada-run-admin
TOKEN_NAME=tada-seed
# The definitions have an organisation of their own, so that the teams of ORG,
# with the agents, have no right there.
DEFINITIONS_ORG=tada
DEFINITIONS=platform-config # internal/protection knows this name
# Signs the first version. All worktrees share one stack, so also this key. For
# development only: a real one belongs to a person (ADR-0036).
DEFINITIONS_KEY=$HOME/.cache/tada/definitions-key
# git for that repository. The same files always give the same commit.
DEFINITIONS_GIT=(env GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
  GIT_AUTHOR_NAME="$ADMIN" GIT_AUTHOR_EMAIL="$ADMIN@example.com" GIT_AUTHOR_DATE=2026-01-01T12:00:00Z
  GIT_COMMITTER_NAME="$ADMIN" GIT_COMMITTER_EMAIL="$ADMIN@example.com" GIT_COMMITTER_DATE=2026-01-01T12:00:00Z git)
# dev/kind/app.sh sets these to seed the cluster instead of compose.
ENV_FILE=${SEED_ENV_FILE:-$ROOT/dev/.env.forgejo}
FORGEJO_ADDRESS=${SEED_FORGEJO_URL:-http://localhost:3000}
GITHUB_STANDIN_ADDRESS=${SEED_GITHUB_STANDIN_URL:-http://localhost:3001}

die() {
  echo "$0: $*" >&2
  exit 1
}

for tool in curl git jq ssh-keygen; do
  command -v "$tool" >/dev/null || die "$tool is not installed"
done

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
REPOS=$work/repos # what push and seed_repo read

# use <instance> : select the Forgejo that the functions below talk to
use() {
  INSTANCE=$1
  case $1 in
    forgejo) URL=$FORGEJO_ADDRESS PREFIX=FORGEJO LAYER=staging ;;
    github-standin) URL=$GITHUB_STANDIN_ADDRESS PREFIX=GITHUB_STANDIN LAYER=product ;;
    *) die "unknown instance $1" ;;
  esac
  as_admin
}

# Credentials are passed to curl on a file descriptor, not as arguments, which
# other processes can see.
as_admin() { AUTH="user = \"$ADMIN:$ADMIN_PASSWORD\""; }
as_token() { AUTH="header = \"Authorization: token $1\""; }

# in_forgejo <command...> : run a command in the container of the instance.
# SEED_EXEC is a program that does the same for another environment; it gets the
# instance as its first argument.
in_forgejo() {
  if [[ -n ${SEED_EXEC-} ]]; then
    "$SEED_EXEC" "$INSTANCE" "$@"
  else
    docker compose -f "$ROOT/dev/compose/compose.yaml" exec -T "$INSTANCE" "$@"
  fi
}

# request <method> <path> [json] : set STATUS and BODY
request() {
  local args=(--silent --show-error --request "$1" --output "$work/body" --write-out '%{http_code}')
  if (($# > 2)); then args+=(--header 'Content-Type: application/json' --data-binary @-); fi
  STATUS=$(curl "${args[@]}" --config <(echo "$AUTH") "$URL/api/v1$2" <<<"${3-}") ||
    die "$INSTANCE does not answer on $URL; run 'make dev-up' first"
  BODY=$(<"$work/body")
}

# api <method> <path> [json] : like request, but an error status ends the script
api() {
  request "$@"
  ((STATUS < 400)) || die "$INSTANCE: $1 $2 returned $STATUS: $BODY"
}

# exists <path>
exists() {
  request GET "$1"
  case $STATUS in
    200 | 204) return 0 ;;
    404) return 1 ;;
    *) die "$INSTANCE: GET $1 returned $STATUS: $BODY" ;;
  esac
}

# env_get <name> : the value in ENV_FILE, or nothing
env_get() {
  if [[ -f $ENV_FILE ]]; then sed -n "s/^$1=//p" "$ENV_FILE"; fi
}

# token_works <token> <user>
token_works() {
  [[ -n $1 ]] || return 1
  as_token "$1"
  request GET /user
  as_admin
  [[ $STATUS == 200 && $(jq -r .login <<<"$BODY") == "$2" ]]
}

# push <repo> <branch, or full name of a ref>
push() {
  local ref=$2
  [[ $ref == refs/* ]] || ref=refs/heads/$ref
  git_admin push "$1" "$ref:${3:-$ref}"
}

# git_admin <push or fetch> <repo> <refspec...>
git_admin() {
  local basic command=$1 repo=$2
  shift 2
  basic=$(printf %s "$ADMIN:$ADMIN_PASSWORD" | base64 -w0)
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_COUNT=1 \
    GIT_CONFIG_KEY_0=http.extraHeader GIT_CONFIG_VALUE_0="Authorization: Basic $basic" \
    git -C "$REPOS/$repo" "$command" --quiet --no-tags "$URL/$ORG/$repo.git" "$@" \
    2>"$work/log" || die "$INSTANCE: cannot $command $repo $*: $(<"$work/log")"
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
    branches+=" $(git -C "$REPOS/$repo" for-each-ref --format='%(refname:short)' refs/heads | grep -vx main || true)"
  fi
  for branch in $branches; do
    if ! exists "/repos/$ORG/$repo/branches/$(jq -rn --arg b "$branch" '$b | @uri')"; then
      push "$repo" "$branch"
      echo "  pushed $ORG/$repo $branch"
    fi
  done
}

# protected_lists : the lists that count. SEED_TADA_PATHS=1 adds the one for
# tada's own repository.
protected_lists() {
  cat "$ROOT/definitions/protected-paths/common.txt" ${SEED_TADA_PATHS:+"$ROOT/definitions/protected-paths/tada.txt"}
}

# The files of the protected lists as Forgejo wants them:
# separated by semicolons, where * stops at a dot or a slash and ** does not,
# and **/name does not match a name in the root.
protected_patterns() {
  protected_lists | sed -e 's/ *$//' -e '/^#/d' -e '/^$/d' -e 's/\*/**/g' |
    while IFS= read -r pattern; do
      case $pattern in
        /*) printf '%s;%s/**\n' "${pattern#/}" "${pattern#/}" ;;
        *) printf '%s;%s/**;**/%s;**/%s/**\n' "$pattern" "$pattern" "$pattern" "$pattern" ;;
      esac
    done | paste -sd ';'
}

# build_definitions <directory> : a repository with the definitions of this
# checkout. The same files always give the same commit.
build_definitions() {
  local repo=$1/$DEFINITIONS git=("${DEFINITIONS_GIT[@]}")
  mkdir -p "$repo"
  cp -r "$ROOT"/definitions/{agents,gates,guides,pipelines,prompts} "$repo"
  # shellcheck disable=SC2016 # Markdown
  printf '%s\n' '# platform-config' '' \
    'What tada (Think, Architect, Develop, Assure) may do, and how it is judged. A change counts only once the owner has merged it and signed a version: `docs/runbooks/platform-config.md` in the repository of tada.' >"$repo/README.md"
  "${git[@]}" init --quiet --template= --object-format=sha1 --initial-branch=main "$repo"
  "${git[@]}" -C "$repo" add --all
  "${git[@]}" -C "$repo" commit --quiet --message 'The definitions of phase 1'

  if [[ ! -s $DEFINITIONS_KEY ]]; then
    mkdir -p "$(dirname "$DEFINITIONS_KEY")"
    ssh-keygen -q -t ed25519 -N '' -C 'local development' -f "$DEFINITIONS_KEY"
  fi
  sign_definitions "$repo" 1 main
}

# sign_definitions <repository> <version> <commit> : what `tada definitions sign`
# does, without a person. The files of the commit are in the working tree.
sign_definitions() {
  local repo=$1 sum
  sum=$(cd "$repo" && find agents gates guides pipelines prompts -type f | LC_ALL=C sort | xargs sha256sum | sha256sum | cut -d' ' -f1)
  "${DEFINITIONS_GIT[@]}" -C "$repo" -c gpg.format=ssh -c user.signingkey="$DEFINITIONS_KEY" \
    tag --sign --message "Definitions v$2"$'\n\n'"definitions-sha256: $sum" "v$2" "$3"
}

# release_definitions : the definitions of this checkout as the next version, if
# the last one has others. Runs follow the newest version, and not the checkout.
release_definitions() {
  local repo=$REPOS/$DEFINITIONS last commit
  git_admin fetch "$DEFINITIONS" '+refs/heads/main:refs/seeded/main' '+refs/tags/v*:refs/seeded/v*'
  last=$(git -C "$repo" for-each-ref --format='%(refname:lstrip=2)' 'refs/seeded/v*' | sort --version-sort | tail -n 1)
  if git -C "$repo" diff --quiet "refs/seeded/$last" main; then return 0; fi
  commit=$("${DEFINITIONS_GIT[@]}" -C "$repo" commit-tree --message 'The definitions of another checkout' -p refs/seeded/main 'main^{tree}')
  sign_definitions "$repo" $((${last#v} + 1)) "$commit"
  # Nobody may push to main, so the rule goes for a moment.
  api DELETE "/repos/$ORG/$DEFINITIONS/branch_protections/main"
  push "$DEFINITIONS" "refs/tags/v$((${last#v} + 1))^{commit}" refs/heads/main
  protect_definitions
  push "$DEFINITIONS" "refs/tags/v$((${last#v} + 1))"
  echo "  signed version $((${last#v} + 1)) of the definitions"
}

# set_rule <repo> <rule as json> : create or change a branch protection rule
set_rule() {
  local name path="/repos/$ORG/$1/branch_protections"
  name=$(jq -r '.rule_name | @uri' <<<"$2")
  if exists "$path/$name"; then
    api PATCH "$path/$name" "$2"
  else
    api POST "$path" "$2"
  fi
}

# Product: nobody pushes to main, and a pull request that changes a protected
# file cannot be merged with the bot's rights, not even after approval. No
# required status checks yet: without an Actions runner they never report, and
# nothing could be merged.
protect_product() {
  set_rule "$1" "$(jq -n --arg files "$(protected_patterns)" --arg admin "$ADMIN" '{
    rule_name: "main", enable_push: false, protected_file_patterns: $files,
    required_approvals: 1, enable_approvals_whitelist: true, approvals_whitelist_username: [$admin],
    block_on_rejected_reviews: true, dismiss_stale_approvals: true}')"
}

# Staging: only tada's services write to branches and tags. It cannot also name
# the protected files, because the bot has to bring in what people changed on
# the product, and Forgejo then refuses even an administrator.
protect_staging() {
  set_rule "$1" "$(jq -n --arg admin "$ADMIN" --arg bot "$BOT" '{
    rule_name: "**", enable_push: true, enable_push_whitelist: true, push_whitelist_usernames: [$admin, $bot],
    enable_merge_whitelist: true, merge_whitelist_usernames: [$bot]}')"
  api GET "/repos/$ORG/$1/tag_protections"
  if [[ $(jq length <<<"$BODY") == 0 ]]; then
    api POST "/repos/$ORG/$1/tag_protections" \
      "$(jq -n --arg admin "$ADMIN" --arg bot "$BOT" '{name_pattern: "*", whitelist_usernames: [$admin, $bot]}')"
  fi
}

# The definitions (ADR-0016, ADR-0036): only the owner writes, and main changes
# only by a pull request. The rules are those of internal/protection. Call it
# with ORG=$DEFINITIONS_ORG.
protect_definitions() {
  set_rule "$DEFINITIONS" "$(jq -n --arg admin "$ADMIN" '{
    rule_name: "**", enable_push: true, enable_push_whitelist: true, push_whitelist_usernames: [$admin],
    enable_merge_whitelist: true, merge_whitelist_usernames: [$admin]}')"
  set_rule "$DEFINITIONS" "$(jq -n --arg admin "$ADMIN" '{
    rule_name: "main", enable_push: false, enable_merge_whitelist: true, merge_whitelist_usernames: [$admin],
    required_approvals: 1, enable_approvals_whitelist: true, approvals_whitelist_username: [$admin],
    block_on_rejected_reviews: true, dismiss_stale_approvals: true}')"
  api GET "/repos/$ORG/$DEFINITIONS/tag_protections"
  if [[ $(jq length <<<"$BODY") == 0 ]]; then
    api POST "/repos/$ORG/$DEFINITIONS/tag_protections" "$(jq -n --arg admin "$ADMIN" '{name_pattern: "*", whitelist_usernames: [$admin]}')"
  fi
  api PUT "/repos/$ORG/$DEFINITIONS/collaborators/$BOT" '{"permission": "read"}'
}

# protect_run <repo> <branch> : open one existing branch to the agent, without
# the protected files. A rule with an exact name wins over "**". The branch
# comes first: Forgejo compares a new branch with nothing, so with this rule
# every protected file that already exists would count as a change.
protect_run() {
  set_rule "$1" "$(jq -n --arg name "$2" --arg files "$(protected_patterns)" --arg agent "$AGENT" '{
    rule_name: $name, enable_push: true, enable_push_whitelist: true, push_whitelist_usernames: [$agent],
    enable_merge_whitelist: true, protected_file_patterns: $files}')"
}
