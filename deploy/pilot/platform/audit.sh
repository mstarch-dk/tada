#!/usr/bin/env bash
# Write as a metric how long the oldest entry of the audit log has been waiting
# for its copy: 0 when all are copied. It compares the database with the bucket
# and does not ask audit-copier, which may hang or say that all is well. A timer
# runs it. After an error there is no metric, which raises an alert too.
set -euo pipefail
metrics=/var/lib/prometheus/node-exporter/tada-audit.prom
trap 'rm -f "$metrics.new"; [[ ${ok:-} ]] || rm -f "$metrics"' EXIT

# Nothing to see before the first deployment.
grep --quiet --line-regexp audit-copier /etc/tada/services 2>/dev/null || { ok=1; exit 0; }

# Each object has entries as lines of JSON; keys are in the order of the numbers.
last=0
key=$(docker exec tada-minio-1 mc ls --recursive --json local/audit-log | jq --raw-output .key | tail -n 1)
if [[ -n $key ]]; then
  last=$(docker exec tada-minio-1 mc cat "local/audit-log/$key" | tail -n 1 | jq .id)
fi
[[ $last =~ ^[0-9]+$ ]] || { echo "$key has no number" >&2; exit 1; }
waiting=$(docker exec tada-postgres-1 psql --no-psqlrc --username postgres --dbname tada --quiet --tuples-only --no-align --command \
  "SELECT coalesce(ceil(extract(epoch FROM now() - min(occurred_at))), 0) FROM events WHERE id > $last")
[[ $waiting =~ ^[0-9]+$ ]] || { echo "the database did not answer" >&2; exit 1; }

printf '# TYPE tada_audit_waiting_seconds gauge\ntada_audit_waiting_seconds %s\n' "$waiting" >"$metrics.new"
chmod 644 "$metrics.new"
mv "$metrics.new" "$metrics"
ok=1
