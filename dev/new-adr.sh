#!/usr/bin/env bash
# Create the next numbered ADR from the template and add it to the index.
# Usage: dev/new-adr.sh "title"   (normally run as: make adr NEW="title")
set -euo pipefail

title=${1:-}
slug=$(printf '%s' "$title" | tr '[:upper:]' '[:lower:]' | LC_ALL=C tr -cs 'a-z0-9' '-' | sed 's/^-*//; s/-*$//')
if [[ -z $slug || $title == *$'\n'* ]]; then
  echo 'usage: make adr NEW="title" (one line, with at least one letter or digit)' >&2
  exit 2
fi

cd "$(dirname "${BASH_SOURCE[0]}")/../docs/adr"
marker='<!-- adr-index-end'
if ! grep -qF -- "$marker" README.md; then
  echo "docs/adr/README.md: index marker '$marker' not found" >&2
  exit 1
fi

last=0
# The numbers in README.md include those of retired ADRs, which are not reused.
for n in $(printf '%s\n' [0-9][0-9][0-9][0-9]-*.md | cut -c1-4) $(sed -nE 's/^\| \[?([0-9]{4})\]?.*/\1/p' README.md); do
  n=$((10#$n))
  if ((n > last)); then last=$n; fi
done
num=$(printf '%04d' $((last + 1)))
file=$num-$slug.md

# Titles go through the environment so that no character in them is special.
export ADR_HEADING="# ADR-$num: $title" ADR_DATE="- **Date:** $(date +%F)"
export ADR_ROW="| [$num]($file) | ${title//|/\\|} | Proposed |"

awk '/^# ADR-NNNN/ { print ENVIRON["ADR_HEADING"]; next }
     /^- \*\*Date:\*\*/ { print ENVIRON["ADR_DATE"]; next }
     { print }' 0000-template.md > "$file"

tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
awk -v marker="$marker" 'index($0, marker) == 1 { print ENVIRON["ADR_ROW"] } { print }' README.md > "$tmp"
cat "$tmp" > README.md

echo "created docs/adr/$file"
