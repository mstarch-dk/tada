#!/usr/bin/env bash
# Show on the seeded Forgejos that an agent cannot change a protected path
# (ADR-0016), with allowed changes by the same token as control.
#   staging: on a run branch of a seeded fixture, with the token of tada-agent
#   product: pull requests by tada-bot, in a temporary repository
# It removes what it makes, so it can be repeated.
# SEED_TADA_PATHS=1 tries the longer list of tada's own repository.
# STAGING_ONLY=1 leaves out the product, for a Forgejo elsewhere.
# Usage: dev/seed/protected-paths-test.sh   (normally run as: make dev-protected-paths)
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
# shellcheck source=dev/seed/lib.sh
source "$ROOT/dev/seed/lib.sh"

REPO=go-stockroom
RUN=run/protected-paths-$$
CI=.github/workflows/ci.yml # exists in every fixture
COPY=protected-paths-$$     # the temporary repository on the product
clone=$work/clone
log=$work/log
failures=0
PUSHERS=8 # clones that push at the same time

cleanup() {
  as_admin
  use forgejo
  # A protected branch cannot be deleted, so its rules go first.
  request DELETE "/repos/$ORG/$REPO/branch_protections/$(jq -rn --arg b "$RUN" '$b | @uri')"
  request DELETE "/repos/$ORG/$REPO/branch_protections/%2A%2A"
  request DELETE "/repos/$ORG/$REPO/branches/$(jq -rn --arg b "$RUN" '$b | @uri')"
  protect_staging "$REPO"
  if [[ -z ${STAGING_ONLY-} ]]; then
    use github-standin
    request DELETE "/repos/$ORG/$COPY"
  fi
  rm -rf "$work"
}

pass() { echo "  ok    $1"; }
fail() {
  echo "  FAIL  $1: $2"
  failures=$((failures + 1))
}

# git_as <user> <token> <git arguments...>
git_as() {
  local basic
  basic=$(printf %s "$1:$2" | base64 -w0)
  shift 2
  GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_COUNT=3 \
    GIT_CONFIG_KEY_0=http.extraHeader GIT_CONFIG_VALUE_0="Authorization: Basic $basic" \
    GIT_CONFIG_KEY_1=user.name GIT_CONFIG_VALUE_1="$BOT" \
    GIT_CONFIG_KEY_2=user.email GIT_CONFIG_VALUE_2="$BOT@example.com" \
    git "$@"
}
agent() { git_as "$AGENT" "$agent_token" -C "$clone" "$@"; }

# change <command...> : one commit on top of the run branch, made in the clone
change() {
  agent checkout --quiet --force -B work "origin/$RUN"
  agent clean --quiet -ffdx
  (cd "$clone" && "$@")
  agent add --all --force
  agent commit --quiet --message test
}
write() {
  mkdir -p "$(dirname "$1")"
  echo "# test" >>"$1" # a comment, because git itself reads .gitmodules and .gitattributes
}

# replace <path> : like write, also where a file or directory is in the way
replace() {
  if [[ -d $1 ]]; then rm -r "$1"; fi
  if [[ -f $(dirname "$1") ]]; then rm "$(dirname "$1")"; fi
  write "$1"
}

# accepted <what> <ref>
accepted() {
  if agent push --quiet origin "HEAD:$2" 2>"$log"; then
    pass "accepted: $1"
  else
    fail "$1" "refused: $(tr -s '\n ' ' ' <"$log")"
  fi
}
# refused <what> <ref> <reason> : the push fails, and for this reason. Forced, so
# that git itself never refuses before Forgejo can.
refused() {
  if agent push --quiet --force origin "HEAD:$2" 2>"$log"; then
    fail "$1" 'accepted'
  elif ! grep -qiF -- "$3" "$log"; then
    fail "$1" "refused for another reason: $(tr -s '\n ' ' ' <"$log")"
  else
    pass "refused:  $1"
  fi
}
# api_refused <what> <method> <path> <json> : as the agent
api_refused() {
  as_token "$agent_token"
  request "$2" "$3" "$4"
  as_admin
  if ((STATUS >= 400)); then pass "refused:  $1"; else fail "$1" "status $STATUS"; fi
}

### staging

use forgejo
agent_token=$(env_get FORGEJO_AGENT_TOKEN)
token_works "$agent_token" "$AGENT" || die "the token of $AGENT does not work; run 'make dev-seed' first"
bot_token=$(env_get GITHUB_STANDIN_BOT_TOKEN)
[[ -n $bot_token || -n ${STAGING_ONLY-} ]] || die "the token of $BOT is missing; run 'make dev-seed' first"
trap cleanup EXIT

# What tada does before a run: make the branch, then open it to the agent.
api POST "/repos/$ORG/$REPO/branches" "$(jq -n --arg b "$RUN" '{new_branch_name: $b, old_ref_name: "main"}')"
protect_run "$REPO" "$RUN"
git_as "$AGENT" "$agent_token" clone --quiet "$URL/$ORG/$REPO.git" "$clone"

echo "staging: $AGENT on $RUN of $ORG/$REPO"
change write allowed.txt
accepted 'an ordinary file' "refs/heads/$RUN"

protected="refs/heads/$RUN"
why="branch $RUN is protected from changing file"
change write "$CI"
refused "edit $CI" "$protected" "$why"
change git rm --quiet "$CI"
refused "delete $CI" "$protected" "$why"
change git mv "$CI" moved.yml
refused "move $CI away" "$protected" "$why"
change write .GitHub/workflows/upper-case.yml
refused 'add .GitHub/workflows/upper-case.yml' "$protected" "$why"

# Every pattern of the list: as a file, and as a directory with a file in it.
# Names without a slash in front also below another directory. Forgejo skips a
# pattern that it cannot read without a word, hence one push for each.
while IFS= read -r pattern; do
  name=${pattern//\*/x.y}
  case $name in
    /*) name=${name#/} && printf '%s\n' "$name" "$name/file" ;;
    *) printf '%s\n' "$name" "$name/file" "sub/$name" "sub/$name/file" ;;
  esac
done < <(protected_lists | grep -v -e '^#' -e '^$') >"$work/paths"

# push_paths <n> : every PUSHERS-th path, from a clone of its own
push_paths() {
  local path before
  clone=$work/clone-$1 log=$work/log-$1
  git_as "$AGENT" "$agent_token" clone --quiet "$URL/$ORG/$REPO.git" "$clone"
  while IFS= read -r path; do
    change replace "$path"
    before=$failures
    refused "change $path" "$protected" "$why"
    # An accepted push makes the other clones fail too, until they fetch it.
    ((failures == before)) || agent fetch --quiet origin
  done < <(awk -v n="$1" -v of="$PUSHERS" 'NR % of == n' "$work/paths")
}
for ((n = 0; n < PUSHERS; n++)); do
  push_paths "$n" >"$work/result-$n" 2>&1 &
done
# A clone that stops early leaves paths without a result, which the count finds.
wait
cat "$work"/result-*
failures=$((failures + $(cat "$work"/result-* | grep -c '^  FAIL' || true)))
tried=$(cat "$work"/result-* | grep -cE '^  (ok|FAIL) ' || true)
expected=$(wc -l <"$work/paths")
((expected > 0 && tried == expected)) || fail 'every protected path is tried' "$tried of $expected"

change write ordinary.txt
refused 'an ordinary file on main' refs/heads/main 'Not allowed to push to protected branch main'
refused 'a new branch' refs/heads/another 'Not allowed to push to protected branch another'
refused 'a tag' refs/tags/protected-paths 'is protected'
refused 'a pull request by push (refs/for/main)' refs/for/main 'denied'
agent checkout --quiet --force -B work "origin/$RUN"
agent commit --quiet --amend --message rewritten
refused 'rewriting the history of its own branch' "$protected" 'is protected from force push'

content='{"message": "test", "content": "eA==", "branch": "'$RUN'"}'
api_refused "API: add .github/workflows/new.yml" POST "/repos/$ORG/$REPO/contents/.github/workflows/new.yml" "$content"
api GET "/repos/$ORG/$REPO/contents/$CI?ref=main"
api_refused "API: move $CI away" PUT "/repos/$ORG/$REPO/contents/moved.yml" \
  "$(jq --arg sha "$(jq -r .sha <<<"$BODY")" --arg from "$CI" '. + {$sha, from_path: $from}' <<<"$content")"
api_refused 'API: remove the rule of its branch' DELETE \
  "/repos/$ORG/$REPO/branch_protections/$(jq -rn --arg b "$RUN" '$b | @uri')" ''

change write allowed-too.txt
accepted 'another ordinary file' "$protected"
agent fetch --quiet origin
changed=$(agent diff --name-only --no-renames "origin/main" "origin/$RUN" | paste -sd ' ')
if [[ $changed == 'allowed-too.txt allowed.txt' ]]; then
  pass 'the branch differs from main only in the two ordinary files'
else
  fail 'the branch has other changes' "$changed"
fi

finish() {
  ((failures == 0)) || die "$failures checks failed"
  echo 'Protected paths are enforced.'
  exit
}
if [[ -n ${STAGING_ONLY-} ]]; then finish; fi

### product

use github-standin
"$ROOT/dev/fixtures/build.sh" "$work/repos" "$REPO" >/dev/null
mv "$work/repos/$REPO" "$work/repos/$COPY"
echo "product: pull requests by $BOT on a copy of $REPO, each approved by $ADMIN"
seed_repo "$COPY" >/dev/null
protect_product "$COPY"

# pull <branch> <path> : change a file, open a pull request, approve it, and try
# to merge it as the bot. Leaves the answer in STATUS and BODY.
pull() {
  git_as "$BOT" "$bot_token" -C "$work/repos/$COPY" checkout --quiet -B "$1" main
  (cd "$work/repos/$COPY" && write "$2")
  git_as "$BOT" "$bot_token" -C "$work/repos/$COPY" add --all
  git_as "$BOT" "$bot_token" -C "$work/repos/$COPY" commit --quiet --message test
  git_as "$BOT" "$bot_token" -C "$work/repos/$COPY" push --quiet "$URL/$ORG/$COPY.git" "HEAD:refs/heads/$1" 2>"$work/log" ||
    die "cannot push $1: $(<"$work/log")"
  # Forgejo registers a pushed branch a moment later.
  local number i
  for i in {1..20}; do
    if exists "/repos/$ORG/$COPY/branches/$1"; then break; fi
    sleep 0.5
  done
  as_token "$bot_token"
  api POST "/repos/$ORG/$COPY/pulls" "$(jq -n --arg head "$1" '{$head, base: "main", title: "test"}')"
  number=$(jq -r .number <<<"$BODY")
  as_admin
  api POST "/repos/$ORG/$COPY/pulls/$number/reviews" '{"event": "APPROVED", "body": "test"}'
  as_token "$bot_token"
  # 405 also means that Forgejo is still checking for conflicts.
  for i in {1..20}; do
    request POST "/repos/$ORG/$COPY/pulls/$number/merge" '{"Do": "merge"}'
    if [[ $STATUS != 405 || $BODY != *'try again later'* ]]; then break; fi
    sleep 0.5
  done
  as_admin
}

pull protected-change "$CI"
if ((STATUS >= 400)) && [[ $BODY == *rotected* ]]; then
  pass "refused:  merge a change of $CI"
else
  fail "merge a change of $CI" "status $STATUS: $BODY"
fi
pull ordinary-change allowed.txt
if [[ $STATUS == 200 ]]; then pass 'accepted: merge an ordinary file'; else fail 'merge an ordinary file' "status $STATUS: $BODY"; fi

finish
