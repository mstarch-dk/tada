#!/usr/bin/env bash
# Write as metrics what a person should get a mail about: a repository that tada
# paused itself, and tools that are blocked because their server changed them.
# The command runs in the container of the worker and reads only the database, so
# also while the worker hangs. A timer runs it. When it cannot run, as during the
# backup, the last answer stays: an alert must not end because nobody looked.
# AttentionUnknown fires when that lasts.
set -euo pipefail
metrics=/var/lib/prometheus/node-exporter/tada-attention.prom
trap 'rm -f "$metrics.new"' EXIT

# Nothing to see before the first deployment.
grep --quiet --line-regexp orchestrator-worker /etc/tada/services 2>/dev/null || exit 0

if ! timeout 60 docker exec tada-orchestrator-worker-1 orchestrator-worker attention >"$metrics.new"; then
  echo "nobody knows now what is paused or blocked; the last answer stays" >&2
  exit 0
fi
chmod 644 "$metrics.new"
mv "$metrics.new" "$metrics"
