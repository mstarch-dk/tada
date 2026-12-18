#!/usr/bin/env bash
# Lint every chart with its own defaults and each environment's chart with each
# values file, and check that kind runs the same image versions as compose.
# Usage: deploy/helm/lint.sh   (normally run as: make helm-lint)
set -euo pipefail
cd "$(dirname "$0")"
HELM=${HELM:-helm}

find . -name Chart.yaml | sort | while read -r chart; do
  chart=$(dirname "$chart")
  "$HELM" lint --strict --quiet "$chart"
  echo "ok    $chart"
done

for values in values-*.yaml; do
  for chart in tada-deps tada; do
    "$HELM" lint --strict --quiet "$chart" --values "$values"
    "$HELM" template "$chart" "$chart" --values "$values" >/dev/null
    echo "ok    $chart with $values"
  done
done

images=$("$HELM" template tada-deps tada-deps --values values-kind.yaml |
  sed -nE 's/^ *(- )?image: ([^ ]+).*/\2/p' | sort -u)
[ -n "$images" ] || { echo "found no images in tada-deps" >&2; exit 1; }
for image in $images; do
  grep -qF "image: $image" ../../dev/compose/compose.yaml ||
    { echo "$image is not in dev/compose/compose.yaml; keep the versions equal" >&2; exit 1; }
done
echo "ok    image versions equal compose"
