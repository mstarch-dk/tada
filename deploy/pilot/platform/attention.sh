#!/usr/bin/env bash
# Write as metrics what a person should get a mail about: a repository that tada
# paused itself, tools that are blocked because their server changed them, and
# versions of the definitions that nobody with the key has signed. The commands
# run in the container of the worker, so also while the worker hangs. The first
# reads only the database, the second also asks Forgejo. A timer runs it. When it cannot run, as during the
# backup, the last answer stays: an alert must not end because nobody looked.
# AttentionUnknown and DefinitionsUnknown fire when that lasts.
set -euo pipefail
directory=/var/lib/prometheus/node-exporter
trap 'rm -f "$directory"/tada-{attention,definitions}.prom.new' EXIT

# Nothing to see before the first deployment.
grep --quiet --line-regexp orchestrator-worker /etc/tada/services 2>/dev/null || exit 0

# look <command of orchestrator-worker> <what stays unknown without it>
look() {
  local metrics=$directory/tada-$1.prom
  if ! timeout 60 docker exec tada-orchestrator-worker-1 orchestrator-worker "$1" >"$metrics.new"; then
    echo "nobody knows now $2; the last answer stays" >&2
    return 0
  fi
  chmod 644 "$metrics.new"
  mv "$metrics.new" "$metrics"
}
look attention "what is paused or blocked"
look definitions "whether somebody else signed definitions"
