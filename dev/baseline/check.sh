#!/usr/bin/env bash
# Check the patch of a market-radar run in a container without internet.
# Usage: dev/baseline/check.sh <run directory> [hidden tests, such as b01]
set -euo pipefail

run=$(cd "$1" && pwd) bug=${2:-}
hidden=${BASELINE_HIDDEN:-$HOME/tada-baseline/candidates/test_hidden.py}
[[ -s $run/patch.diff ]] || { echo 'no usable patch' >&2; exit 1; }
# The results are private to the owner, but the user in the container has another id.
share=$(mktemp -d)
trap 'rm -rf "$share"' EXIT
chmod 755 "$share"
install -m 644 "$run/patch.diff" "$share/patch.diff"
args=(--rm --interactive --init --network none --cap-drop ALL --security-opt no-new-privileges --cpus 6 --memory 8g
  --mount "type=bind,readonly,source=$share,target=/share" --env "BUG=$bug" --entrypoint bash)
if [[ -n $bug ]]; then install -m 644 "$hidden" "$share/hidden.py"; fi

# The sandbox image has the commit that the run started from.
docker run "${args[@]}" "$(jq -r .sandbox_image "$run/result.json")" -s <<'EOF' | tee "$run/check.log"
failed=0
check() {
  local name=$1 start=$SECONDS; shift
  if "$@" >/tmp/out 2>&1; then echo "PASS  $name ($((SECONDS - start)) s): $(tail -1 /tmp/out)"
  else echo "FAIL  $name ($((SECONDS - start)) s)"; tail -40 /tmp/out; failed=1; fi
}
git update-index -q --refresh  # the files were copied into the image
git apply --index /share/patch.diff || { echo "FAIL  the patch does not apply"; exit 1; }
echo "changed: $(git diff --cached --shortstat)"
if [[ -n $BUG ]]; then
  cp /share/hidden.py tests/test_hidden.py
  check "hidden tests $BUG" uv run pytest -q tests/test_hidden.py -k "$BUG"
  rm tests/test_hidden.py
  # New tests must fail on the old code, or they do not cover the bug.
  tests=$(git diff --cached --name-only -- tests | grep '/test_.*\.py$')
  git diff --cached --binary -- src >/tmp/src.diff
  git apply --index --reverse /tmp/src.diff
  if [[ -z $tests ]]; then echo 'NOTE  the patch has no new tests'
  elif uv run pytest -q $tests >/tmp/out 2>&1; then echo 'NOTE  the tests of the patch also pass without its fix'
  else echo "GOOD  without the fix: $(tail -1 /tmp/out)"; fi
  git apply --index /tmp/src.diff
fi
check ruff uv run ruff check
check mypy uv run mypy
check layers uv run lint-imports
if ! git diff --cached --quiet -- web; then check 'web tests' pnpm -C web test; check 'web build' pnpm -C web build; fi
check 'all tests' uv run pytest -q
exit $failed
EOF
