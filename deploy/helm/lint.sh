#!/usr/bin/env bash
# Lint every chart with its own defaults and each environment's chart with each
# values file, check that kind runs the same images as compose, that the chart
# of tada refuses an image without a digest, that only kind has the
# development login, and that the services with git have an init process.
# Usage: deploy/helm/lint.sh   (normally run as: make helm-lint)
set -euo pipefail
cd "$(dirname "$0")"
HELM=${HELM:-helm}
zeros=$(printf '0%.0s' {1..64})
own_image=(--set "image=tada@sha256:$zeros" --set "orchestratorWorker.image=tada-worker@sha256:$zeros") # set at install time; only tada reads them

find . -name Chart.yaml | sort | while read -r chart; do
  chart=$(dirname "$chart")
  "$HELM" lint --strict --quiet "$chart" "${own_image[@]}" --set handler=runsc
  echo "ok    $chart"
done

for values in values-*.yaml; do
  for chart in tada-deps tada tada-sandboxes; do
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
if "$HELM" template tada tada --values values-kind.yaml "${own_image[@]}" --set orchestratorWorker.image=tada-worker:dev >/dev/null 2>&1; then
  echo "the chart tada accepts an image of the worker without a digest" >&2
  exit 1
fi
echo "ok    tada refuses an image without a digest"

for environment in staging prod; do
  api=$("$HELM" template tada tada --values "values-$environment.yaml" "${own_image[@]}" --show-only templates/api.yaml)
  grep -qF '{name: AUTH, value: "oidc"}' <<<"$api" && grep -qF "{name: ENVIRONMENT, value: \"$environment\"}" <<<"$api" ||
    { echo "values-$environment.yaml does not log people in through Dex" >&2; exit 1; }
done
if "$HELM" template tada tada --values values-staging.yaml "${own_image[@]}" --set login.auth= >/dev/null 2>&1; then
  echo "the chart tada accepts an empty login.auth" >&2
  exit 1
fi
echo "ok    staging and prod log people in through Dex"

for environment in staging prod; do
  worker=$("$HELM" template tada tada --values "values-$environment.yaml" "${own_image[@]}" --show-only templates/orchestrator-worker.yaml)
  class=$("$HELM" template sandboxes tada-sandboxes --namespace tada --values "values-$environment.yaml")
  grep -qF '{name: SANDBOX_ALLOW_WITHOUT_GVISOR, value: "false"}' <<<"$worker" && grep -qx 'handler: runsc' <<<"$class" ||
    { echo "values-$environment.yaml has sandboxes without gVisor" >&2; exit 1; }
done
if "$HELM" template sandboxes tada-sandboxes >/dev/null 2>&1; then
  echo "the chart tada-sandboxes accepts an empty handler" >&2
  exit 1
fi
echo "ok    sandboxes in staging and prod need gVisor"

# git leaves processes behind when it fails; without tini nobody collects them.
for service in integrations orchestrator-worker; do
  grep -qF "command: [tini, --, $service]" <<<"$("$HELM" template tada tada --values values-kind.yaml "${own_image[@]}" --show-only "templates/$service.yaml")" ||
    { echo "the first process of $service is not tini" >&2; exit 1; }
done
echo "ok    the services with git start with tini"

# Only integrations may have a credential for GitHub (threat T20).
app=(--set integrations.enabled=true --set integrations.github.appID=1 --set integrations.github.installation=1)
with_app=$("$HELM" template tada tada --values values-staging.yaml "${own_image[@]}" "${app[@]}")
without=$("$HELM" template tada tada --values values-staging.yaml "${own_image[@]}")
[ "$(grep -c 'secretName: github-app' <<<"$with_app")" = 1 ] && ! grep -qi 'github-app\|GITHUB_' <<<"$without" ||
  { echo "another service than integrations has the key of the GitHub App" >&2; exit 1; }
if "$HELM" template tada tada --values values-staging.yaml "${own_image[@]}" --set integrations.enabled=true >/dev/null 2>&1; then
  echo "the chart tada accepts integrations without a GitHub App" >&2
  exit 1
fi
echo "ok    only integrations has a credential for GitHub"
