#!/usr/bin/env bash
# Write as a metric whether integrations can use GitHub: whether GitHub answers,
# takes the key of the app and gives a token for each repository. The check runs
# in the container of the service, so with its network, settings and key; it does
# not ask the service, to which nothing connects. A timer runs it. The reason
# for a 0 is in the journal of tada-github.
set -euo pipefail
metrics=/var/lib/prometheus/node-exporter/tada-github.prom
trap 'rm -f "$metrics.new"' EXIT

# Nothing to see before the first deployment.
grep --quiet --line-regexp integrations /etc/tada/services 2>/dev/null || exit 0

usable=0
if timeout 150 docker exec tada-integrations-1 integrations check; then usable=1; fi
printf '# TYPE tada_github_usable gauge\ntada_github_usable %s\n' "$usable" >"$metrics.new"
chmod 644 "$metrics.new"
mv "$metrics.new" "$metrics"
