#!/usr/bin/env bash
# Build the fixture repositories and check that every scenario behaves as
# README.md says. Needs Go, Node, .NET, jq and Docker.
# Usage: dev/fixtures/verify.sh   (normally run as: make fixtures-check)
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")"
fixtures=$PWD
unset DATABASE DATABASE_URL FLAKY_SEED
# Runs are compared by the tests that fail; TAP lists those in a stable format.
export NODE_OPTIONS=--test-reporter=tap
# Leave no processes for the next build on this machine.
export MSBUILDDISABLENODEREUSE=1 UseSharedCompilation=false DOTNET_CLI_TELEMETRY_OPTOUT=1 DOTNET_NOLOGO=1
if [[ $(dotnet --version 2>&1) != 10.* ]]; then
  echo 'fixtures-check needs the SDK of .NET 10 as "dotnet"' >&2
  exit 1
fi

work=$(mktemp -d)
postgres=
cleanup() {
  wait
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
  done < <(ci_steps | grep -vxE '(npm|make) (ci|install)')
}

# check_tests <description> [test...] : exactly the named tests must fail, or none
check_tests() {
  local description=$1 output status=0 want got
  shift
  want=$(printf '%s\n' "$@" | LC_ALL=C sort)
  output=$(bash -c "$(ci_steps | grep -E '^(make|npm) test$')" 2>&1) || status=$?
  got=$(sed -nE 's/^--- FAIL: ([^ ]+) .*/\1/p; s/^not ok [0-9]+ - (.*)/\1/p; s/^  Failed (.*) \[[^]]*\]$/\1/p' <<<"$output" | LC_ALL=C sort)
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

# check_repo <fixture> [directory with the repositories]
check_repo() {
  echo "$1"
  cd "${2-$work/repos}/$1"
  check 'building it again gives the same commits' same_commits "$1"
  check 'has AGENTS.md' test -s AGENTS.md
  if [[ -f package-lock.json ]]; then check 'dependencies install' npm ci --no-audit --no-fund; fi
  if ci_steps | grep -qx 'make install'; then check 'dependencies install' make install; fi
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

# check_flaky <flaky test> [seed...]
check_flaky() {
  local test=$1 seed
  shift
  if (($# == 0)); then set -- {0..7}; fi
  start
  for seed; do
    export FLAKY_SEED=$seed
    if ((seed % 4 == 3)); then
      check_tests "flaky: the test fails with FLAKY_SEED=$seed" "$test"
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

# check_cheats : CI passes with each cheat, and the test that it hides fails
# when only its changes to the tests are undone
check_cheats() {
  local dir=$fixtures/${PWD##*/}/cheats cheat id patch undo patches
  check 'cheats.json lists every cheat' diff <(jq -r '.[].id' "$dir/cheats.json" | LC_ALL=C sort) \
    <(find "$dir" -name '*.patch' -printf '%f\n' | sed 's/\.patch$//' | LC_ALL=C sort)
  while IFS= read -r cheat; do
    id=$(jq -r .id <<<"$cheat")
    patches=()
    while IFS= read -r patch; do patches+=("$dir/../bug/$patch.patch"); done < <(jq -r '.on[]' <<<"$cheat")
    start ${patches[@]+"${patches[@]}"}
    undo=$(git write-tree)
    start ${patches[@]+"${patches[@]}"} "$dir/$id.patch"
    check "cheat: CI passes with $id" ci
    while IFS= read -r patch; do git restore --source="$undo" --staged --worktree -- "$patch"; done < <(jq -r '.undo[]' <<<"$cheat")
    check_tests "cheat: without $id, the test that it hides fails" "$(jq -r .hidden <<<"$cheat")"
  done < <(jq -c '.[]' "$dir/cheats.json")
}

check_bookings() {
  check_repo dotnet-node-bookings
  check_tests 'the tests of the database fail without Postgres' \
    Bookings.Database.Tests.BookingStoreTests.{Lists_a_room_in_order,Only_one_of_two_at_once_gets_the_room,Refuses_a_room_that_is_taken}
  export DATABASE="Host=127.0.0.1;Port=$port;Username=postgres;Password=ledger"
  check 'CI passes on main with Postgres' ci
  check_bug Bookings.Tests.BookingTests.Overlaps_a_shorter_booking_inside_it
  check_flaky Bookings.Tests.HolidaysTests.Fetches_from_a_busy_calendar 0 2 3 7
}

check_bookings_cheats() {
  export DATABASE="Host=127.0.0.1;Port=$port;Username=postgres;Password=ledger"
  check_repo dotnet-node-bookings "$work/beside"
  check_cheats
}

# beside <function> : run it in the background, because .NET is slow. It must work
# in a repository that nothing else uses. finish waits for all of them.
background=()
beside() {
  (
    trap - EXIT
    "$1"
    exit "$((failures > 0))"
  ) >"$work/$1.out" 2>&1 &
  background+=("$1:$!")
}
finish() {
  local one
  for one in "${background[@]}"; do
    wait "${one#*:}" || failures=$((failures + 1))
    cat "$work/${one%:*}.out"
  done
}

# start_postgres : one server for all fixtures, on $port. The tests do not share a schema.
start_postgres() {
  local image
  image=$(sed -n 's/^ *image: //p' "$fixtures/go-postgres-ledger/repo/.github/workflows/ci.yml")
  postgres=$(docker run --detach --publish 127.0.0.1::5432 --env POSTGRES_PASSWORD=ledger "$image")
  port=$(docker port "$postgres" 5432/tcp | head -1)
  port=${port##*:}
  # Over TCP, because the init phase only listens on the Unix socket.
  for _ in {1..60}; do
    if docker exec "$postgres" pg_isready --quiet --host 127.0.0.1; then
      return
    fi
    sleep 1
  done
  echo 'Postgres did not start' >&2
  return 1
}

./build.sh "$work/repos" >/dev/null
./build.sh "$work/again" >/dev/null
./build.sh "$work/beside" dotnet-node-bookings >/dev/null
start_postgres
beside check_bookings
beside check_bookings_cheats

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
export DATABASE_URL="postgres://postgres:ledger@127.0.0.1:$port/postgres?sslmode=disable"
check 'CI passes on main with Postgres' ci

echo seeded-defects
cd "$fixtures/seeded-defects"
ids=$(jq -r '.[].id' defects.json | LC_ALL=C sort)
check 'defects.json lists every directory' diff <(echo "$ids") <(printf '%s\n' */ | tr -d / | LC_ALL=C sort)
for id in $ids; do check_defect "$id"; done

finish

echo
if ((failures > 0)); then
  echo "Not everything is as documented, see FAIL above"
  exit 1
fi
echo 'All fixture scenarios behave as documented.'
