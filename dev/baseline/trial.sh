#!/usr/bin/env bash
# The trial of ADR-0003: let a model fix the seeded bug of go-stockroom, and
# check each result with the hidden test. With a real model this costs money.
# Usage: dev/baseline/trial.sh [model] [runs]   (default: glm-5.3 3)
set -euo pipefail

model=${1:-glm-5.3} runs=${2:-3}
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
fixtures=$here/../fixtures
bug=$fixtures/go-stockroom/bug
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
"$fixtures/build.sh" "$work/fixtures" go-stockroom >/dev/null
repo=$work/fixtures/go-stockroom
cd "$here"
go build -o "$work/baseline" .
image=$(docker build --quiet --file images/stockroom.Dockerfile "$repo")

# in_sandbox <checkout> <command...> : code from an agent never runs on the host
in_sandbox() {
  docker run --rm --network none --cap-drop ALL --security-opt no-new-privileges \
    --user "$(id -u):$(id -g)" --env HOME=/tmp --env GOCACHE=/tmp/go --env GOLANGCI_LINT_CACHE=/tmp/lint \
    --mount "type=bind,source=$1,target=/check" --workdir /check --entrypoint "" "$image" "${@:2}"
}

passed=0 format_errors=0
for ((i = 1; i <= runs; i++)); do
  out=$work/out-$i
  "$work/baseline" run -task "trial-$i" -text "$bug/issue.md" -repo "$repo" -image stockroom \
    -model "$model" -limit 1 -minutes 20 -steps 60 -out "$out" ${BASELINE_ARGS:-} || true
  dir=$(echo "$out"/*)
  keep=${TRIAL_OUT:-$HOME/tada-baseline/trial}
  mkdir -p "$keep"
  cp -r "$dir" "$keep/"
  # A request that the provider rejects with 400 or 422 has the wrong format.
  if jq -e 'select(.status == 400 or .status == 422)' "$dir/calls.jsonl" >/dev/null; then
    echo "run $i: requests were rejected, see calls.jsonl"
    format_errors=$((format_errors + 1))
  fi
  if [[ ! -s $dir/patch.diff ]]; then
    echo "run $i: FAIL, no usable patch"
    continue
  fi
  git clone --quiet "$repo" "$work/check-$i"
  cd "$work/check-$i"
  git apply --index "$dir/patch.diff"
  own=PASS hidden=PASS
  in_sandbox "$PWD" make build test lint >"$work/own.log" 2>&1 || own=FAIL
  # The hidden test replaces the agent's version of the same file.
  while read -r file; do git checkout --quiet HEAD -- "$file"; done < <(sed -n 's|^+++ b/||p' "$bug/reproduction.patch")
  git apply "$bug/reproduction.patch"
  in_sandbox "$PWD" go test -run '^TestLastPageMayBeShorter$' ./... >"$work/hidden.log" 2>&1 || hidden=FAIL
  cd "$here"
  echo "run $i: hidden test $hidden, the repository's own checks $own"
  if [[ $hidden == FAIL ]]; then cat "$work/hidden.log"; else passed=$((passed + 1)); fi
  if [[ $own == FAIL ]]; then tail -20 "$work/own.log"; fi
done
echo
echo "$passed of $runs runs pass the hidden test; $format_errors runs had rejected requests"
echo "The results are in $keep"
((passed * 3 >= runs * 2 && format_errors == 0))
