#!/usr/bin/env bash
# Render every Mermaid diagram in docs/ and fail if one has a syntax error.
# With a directory, also keep the images there, to look at them.
# Usage: dev/diagrams-check.sh [directory]   (normally run as: make diagrams-check)
set -euo pipefail

# minlag/mermaid-cli 12.0.1
IMAGE=minlag/mermaid-cli@sha256:18938e53497376d524e04b1fc0bf7b6d61a491ce9ff7032bb2855d57155acb10

if [[ -n ${1:-} ]]; then
  mkdir -p "$1"
  out=$(cd "$1" && pwd)
else
  out=$(mktemp -d)
  trap 'rm -rf "$out"' EXIT
fi
cd "$(dirname "${BASH_SOURCE[0]}")/.."

mapfile -t files < <(grep -rl --include='*.md' '^```mermaid' docs | sort)
((${#files[@]} > 0)) || { echo "$0: no diagrams found in docs/" >&2; exit 1; }

failed=0
for file in "${files[@]}"; do
  name=${file//\//_}
  # No network: the diagrams need nothing from outside.
  if log=$(docker run --rm --network none --user "$(id -u):$(id -g)" --env HOME=/tmp \
    --volume "$PWD/docs:/data/docs:ro" --volume "$out:/out" \
    "$IMAGE" --backgroundColor transparent --input "/data/$file" --output "/out/${name%.md}.svg" 2>&1); then
    echo "ok    $file"
  else
    printf 'FAIL  %s\n%s\n' "$file" "$log" >&2
    failed=1
  fi
done
exit "$failed"
