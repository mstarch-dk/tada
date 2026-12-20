#!/usr/bin/env bash
# Lint every chart with its own defaults and each environment's chart with each
# values file, check that kind runs the same images as compose, and that the chart
# of tada refuses an image without a digest.
# Usage: deploy/helm/lint.sh   (normally run as: make helm-lint)
set -euo pipefail
cd "$(dirname "$0")"
HELM=${HELM:-helm}
own_image=(--set "image=tada@sha256:$(printf '0%.0s' {1..64})") # set at install time; only tada reads it

find . -name Chart.yaml | sort | while read -r chart; do
  chart=$(dirname "$chart")
  "$HELM" lint --strict --quiet "$chart" "${own_image[@]}"
  echo "ok    $chart"
done

for values in values-*.yaml; do
  for chart in tada-deps tada; do
    "$HELM" lint --strict --quiet "$chart" --values "$values" "${own_image[@]}"
    "$HELM" template "$chart" "$chart" --values "$values" "${own_image[@]}" >/dev/null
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

for image in "" localhost:5001/tada:dev; do
  if error=$("$HELM" template tada tada --set "image=$image" 2>&1 >/dev/null); then
    echo "the chart tada accepts the image \"$image\", which has no digest" >&2
    exit 1
  fi
  [[ $error == *digest* ]] || { echo "$error" >&2; exit 1; }
done
echo "ok    tada refuses an image without a digest"
