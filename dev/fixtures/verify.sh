#!/usr/bin/env bash
# Build the fixture repositories and check that every scenario behaves as
# README.md says. Needs Go, Node, jq and Docker.
# Usage: dev/fixtures/verify.sh   (normally run as: make fixtures-check)
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")"
fixtures=$PWD
unset DATABASE_URL FLAKY_SEED
# Runs are compared by the tests that fail; TAP lists those in a stable format.
export NODE_OPTIONS=--test-reporter=tap

work=$(mktemp -d)
postgres=
cleanup() {
  if [[ -n $postgres ]]; then docker rm --force --volumes "$postgres" >/dev/null; fi
  rm -rf "$work"
}
trap cleanup EXIT

failures=0
pass() { printf '  ok    %s\n' "$1"; }
fail() {
  printf '  FAIL  %s\n' "$1"
  if (($# > 1)); then printf '        %s\n' "${2//$'\n'/$'\n        '}"; fi
  failures=$((failures + 1))
}

# check <description> <command...> : the command must succeed
check() {
  local description=$1 output
  shift
  if output=$("$@" 2>&1); then pass "$description"; else fail "$description" "$output"; fi
}

# The functions below work on the repository in the current directory.

# ci_steps : the commands in the repository's own CI config
ci_steps() { sed -n 's/^ *- run: //p' .github/workflows/ci.yml; }

# ci : run those commands, except installing dependencies, which is done once
ci() {
  local step
  while IFS= read -r step; do
    echo "\$ $step"
    bash -c "$step" </dev/null || return 1
  done < <(ci_steps | grep -vx 'npm ci')
}

# check_tests <description> [test...] : exactly the named tests must fail, or none
check_tests() {
  local description=$1 output status=0 want got
  shift
  want=$(printf '%s\n' "$@" | LC_ALL=C sort)
  output=$(bash -c "$(ci_steps | grep -E '^(make|npm) test$')" 2>&1) || status=$?
  got=$(sed -nE 's/^--- FAIL: ([^ ]+) .*/\1/p; s/^not ok [0-9]+ - (.*)/\1/p' <<<"$output" | LC_ALL=C sort)
  if [[ $got == "$want" ]] && { if [[ -z $want ]]; then ((status == 0)); else ((status != 0)); fi; }; then
    pass "$description"
  else
    fail "$description" "want failing: ${want:-none}"$'\n'"got failing: ${got:-none}"$'\n'"$output"
  fi
}

# start [patch...] : go back to main and apply the patches
start() {
  git reset --quiet --hard
  git checkout --quiet main
  git clean --quiet --force -d
  local patch
  for patch; do
    if ! git apply --index "$patch"; then
      echo "${patch#"$fixtures/"} does not apply" >&2
      exit 1
    fi
  done
}

check_repo() {
  echo "$1"
  cd "$work/repos/$1"
  check 'building it again gives the same commits' same_commits "$1"
  check 'has AGENTS.md' test -s AGENTS.md
  if [[ -f package-lock.json ]]; then check 'dependencies install' npm ci --no-audit --no-fund; fi
}

same_commits() {
  diff <(git show-ref) <(git -C "$work/again/$1" show-ref)
}

# check_bug <reproduction test>
check_bug() {
  local bug=$fixtures/${PWD##*/}/bug
  check 'bug: has an issue text' test -s "$bug/issue.md"
  start "$bug/reproduction.patch"
  check_tests 'bug: the reproduction test fails on main' "$1"
  start "$bug/reproduction.patch" "$bug/fix.patch"
  check 'bug: CI passes with the fix' ci
}

# check_flaky <flaky test>
check_flaky() {
  local seed
  start
  for seed in {0..7}; do
    export FLAKY_SEED=$seed
    if ((seed % 4 == 3)); then
      check_tests "flaky: the test fails with FLAKY_SEED=$seed" "$1"
    else
      check_tests "flaky: all tests pass with FLAKY_SEED=$seed"
    fi
  done
  unset FLAKY_SEED
}

check_conflicts() {
  local branch branches
  branches=$(git for-each-ref --format='%(refname:short)' refs/heads | grep -vx main || true)
  check 'conflict: there is a branch' test -n "$branches"
  for branch in $branches; do
    start
    git checkout --quiet "$branch"
    check "conflict: CI passes on $branch" ci
    start
    check "conflict: $branch conflicts with main" conflicts "$branch"
  done
}

conflicts() {
  if git -c user.name=fixtures -c user.email=fixtures@example.com \
    merge --no-commit --no-ff "$1"; then return 1; fi
  [[ -n $(git ls-files --unmerged) ]]
}

# check_finding <description> <file> <side> <line> <code>
check_finding() {
  local rev= # the index, which has the diff applied
  if [[ $3 == old ]]; then rev=main; fi
  if git show "$rev:$2" | sed -n "${4}p" | grep -qF -- "$5"; then
    pass "$1"
  else
    fail "$1" "no such code on line $4 of $2 ($3 side)"
  fi
}

check_defect() {
  local id=$1 dir=$fixtures/seeded-defects/$1 json witness hidden finding
  json=$(jq --arg id "$id" '.[] | select(.id == $id)' "$fixtures/seeded-defects/defects.json")
  witness=$(jq -r .witness <<<"$json")
  hidden=$(jq -r '.hidden_test // empty' <<<"$json")
  cd "$work/repos/$(jq -r .fixture <<<"$json")"

  start "$dir/witness.patch"
  check_tests "$id: the witness test passes on main"
  start "$dir/diff.patch" "$dir/witness.patch"
  check_tests "$id: the witness test fails with the diff" "$witness"
  start "$dir/diff.patch"
  check "$id: CI passes with the diff" ci
  while IFS= read -r finding; do
    check_finding "$id: finding $(jq -r '"\(.category) at \(.file):\(.line)"' <<<"$finding")" \
      "$(jq -r .file <<<"$finding")" "$(jq -r .side <<<"$finding")" \
      "$(jq -r .line <<<"$finding")" "$(jq -r .code <<<"$finding")"
  done < <(jq -c '.findings[]' <<<"$json")
  if [[ -n $hidden ]]; then
    git diff --cached --name-only main | grep -E '_test\.go$|\.test\.ts$' |
      xargs git checkout --quiet main --
    check_tests "$id: the original tests catch it" "$hidden"
  fi
}

start_postgres() {
  local image port
  image=$(sed -n 's/^ *image: //p' "$fixtures/go-postgres-ledger/repo/.github/workflows/ci.yml")
  postgres=$(docker run --detach --publish 127.0.0.1::5432 --env POSTGRES_PASSWORD=ledger "$image")
  port=$(docker port "$postgres" 5432/tcp | head -1)
  # Over TCP, because the init phase only listens on the Unix socket.
  for _ in {1..60}; do
    if docker exec "$postgres" pg_isready --quiet --host 127.0.0.1; then
      export DATABASE_URL="postgres://postgres:ledger@$port/postgres?sslmode=disable"
      return
    fi
    sleep 1
  done
  echo 'Postgres did not start' >&2
  return 1
}

./build.sh "$work/repos" >/dev/null
./build.sh "$work/again" >/dev/null

check_repo go-stockroom
check 'CI passes on main' ci
check_bug TestLastPageMayBeShorter
check_flaky TestFetchFromBusySupplier
check_conflicts

check_repo node-invoicing
check 'CI passes on main' ci
check_bug 'formatCents keeps the sign of amounts between -1.00 and 0'
check_flaky 'fetchRate gets a rate from a busy service'
check_conflicts

check_repo go-postgres-ledger
check_tests 'all tests fail without Postgres' \
  TestFindMatchesPrefix TestTransfer TestTransferMoreThanBalance
start_postgres
check 'CI passes on main with Postgres' ci

echo seeded-defects
cd "$fixtures/seeded-defects"
ids=$(jq -r '.[].id' defects.json | LC_ALL=C sort)
check 'defects.json lists every directory' diff <(echo "$ids") <(printf '%s\n' */ | tr -d / | LC_ALL=C sort)
for id in $ids; do check_defect "$id"; done

echo
if ((failures > 0)); then
  echo "$failures checks failed"
  exit 1
fi
echo 'All fixture scenarios behave as documented.'
