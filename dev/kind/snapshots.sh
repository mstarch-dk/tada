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
# Not the number of its pods: a job that reaches its time limit may have none.
# Such a job is FailureTarget at once, and Failed only when its pod has ended.
state=
for _ in $(seq 360); do
  conditions=$(in_namespace get job "$job" --output 'jsonpath={range .status.conditions[?(@.status=="True")]}{.type}: {.reason}: {.message}{"\n"}{end}')
  state=$(grep -m 1 -E '^(Complete|Failed|FailureTarget):' <<<"$conditions") || true
  [[ -z $state ]] || break
  sleep 5
done
# The log can be gone with the pod.
in_namespace logs "job/$job" --all-containers || true
case $state in
  Complete:*) ;;
  '') die "$job has not ended after 30 minutes; the snapshots before stay in use" ;;
  *) die "$job did not succeed (${state#*: }); the snapshots before stay in use" ;;
esac
