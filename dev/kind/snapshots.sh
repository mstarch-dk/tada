#!/usr/bin/env bash
# Start the job env-builder of the cluster now, instead of at its next time,
# and wait until it has published the snapshots of its repositories. It builds
# only those whose default branch, toolchain or agent changed.
# Usage: dev/kind/snapshots.sh   (normally run as: make kind-snapshots)
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh
source ./power.sh

use_cluster

in_namespace() { kubectl --namespace "$DEPS_NAMESPACE" "$@"; }
in_namespace get cronjob env-builder >/dev/null 2>&1 || die "env-builder is not installed; run 'make kind-app' first"
job=env-builder-now-$(date +%s)
# Without an owner: the CronJob keeps only its last job, and would delete this one
# when both end at the same time, before the loop below has seen it.
in_namespace create job "$job" --from=cronjob/env-builder --dry-run=client --output json |
  jq 'del(.metadata.ownerReferences) | .spec.ttlSecondsAfterFinished = 3600' |
  in_namespace create --filename - >/dev/null
echo "Started $job; the first build of a repository takes some minutes"
for _ in $(seq 360); do
  status=$(in_namespace get job "$job" --output 'jsonpath={.status.succeeded}/{.status.failed}')
  [[ $status == /* ]] || break
  sleep 5
done
in_namespace logs "job/$job" --all-containers || true
[[ $status == 1/* ]] || die "$job did not succeed ($status); the snapshots before stay in use"
