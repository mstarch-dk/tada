#!/usr/bin/env bash
# Compare the rules of every repository on Forgejo and of the products on GitHub
# with the list of protected paths (ADR-0016), and write the result as metrics.
# A difference raises an alert, and so does a check that did not run. A timer
# runs it every 15 minutes. What differs is in the journal of tada-protection.
#
# The tokens can only read: protection/* in secrets.sops.yaml,
# docs/runbooks/change-pilot-secrets.md. Before the first deployment there is
# nothing to check.
set -euo pipefail
metrics=/var/lib/prometheus/node-exporter/tada-protection.prom
trap 'rm -f "$metrics.new"' EXIT
grep --quiet --line-regexp forgejo /etc/tada/services 2>/dev/null || exit 0
[[ -s /run/tada/env/protection.env ]] ||
  { echo "secrets.sops.yaml has no protection/github_token or protection/forgejo_token: docs/runbooks/change-pilot-secrets.md" >&2; exit 1; }

cd /opt/tada/deploy/pilot/platform
set -a
source /etc/tada/pilot.env
source /etc/tada/images.env
set +a
# The old metrics stay after an error; ProtectionUnknown notices that they age.
docker compose run --rm --no-deps --no-TTY protection protection check -forgejo-all -metrics - >"$metrics.new"
chmod 644 "$metrics.new"
mv "$metrics.new" "$metrics"
