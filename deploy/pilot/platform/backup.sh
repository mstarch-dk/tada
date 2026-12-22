#!/usr/bin/env bash
# Back up the databases, Forgejo's repositories and the object storage to
# $BACKUP_REPOSITORY, encrypted by restic. A timer runs it every night.
#
# Five services stop for as long as it takes, so that what belongs together is
# of the same moment: Forgejo's database and repositories, and the audit log and
# its copy. A copy that is ahead of the database would stop after a restore. Workflows wait in
# Temporal and go on afterwards. Not in the backup: logs, metrics, packages, the
# secrets, which are in your SOPS file, and the transcripts of runs, which would
# outlive their 30 days there (ADR-0027).
set -euo pipefail
set -a
source /etc/tada/pilot.env
source /run/tada/env/backup.env
set +a
export RESTIC_REPOSITORY=$BACKUP_REPOSITORY RESTIC_CACHE_DIR=/var/cache/restic
cd /opt/tada/deploy/pilot/platform
set -a; source /etc/tada/images.env; set +a

# restic itself would try for a quarter of an hour, without a word.
code=0
error=$(timeout 60 restic cat config 2>&1 >/dev/null) || code=$?
case $code in
  0) ;;
  10) restic init ;; # the bucket is still empty
  *) echo "cannot use the storage for backups; is BACKUP_REPOSITORY a bucket that exists, and are the keys right? ${error:-no answer}" >&2; exit 1 ;;
esac

dump=/var/lib/tada/backup
rm -rf "$dump"
mkdir -p -m 700 "$dump"
stopped=(audit-copier api integrations orchestrator-worker forgejo)
trap 'docker compose start "${stopped[@]}" >/dev/null; rm -rf "$dump"' EXIT
begin=$(date +%s)
docker compose stop "${stopped[@]}" >/dev/null 2>&1

# temporal first: a workflow that is a little behind repeats an activity, and
# finds what that has written already.
for database in temporal temporal_visibility tada forgejo dex; do
  without=()
  [[ $database != tada ]] || without=(--exclude-table-data=public.agent_events --exclude-table-data=public.recorded_activities)
  docker compose exec --no-TTY postgres pg_dump --username postgres --format custom "${without[@]}" "$database" >"$dump/$database.dump"
done
volume() { docker volume inspect --format '{{.Mountpoint}}' "tada_$1"; }
restic backup --quiet --host tada-platform --tag pilot --exclude "$(volume minio-data)/recorded-activities/*" "$dump" "$(volume forgejo-data)" "$(volume minio-data)"
docker compose start "${stopped[@]}" >/dev/null 2>&1
echo "the services were stopped for $(($(date +%s) - begin)) seconds"

restic forget --quiet --tag pilot --group-by tags --keep-daily 14 --keep-weekly 8 --keep-monthly 6 --prune
# Each week another part of the data is read again.
restic check --quiet --read-data-subset "$((10#$(date +%U) % 10 + 1))/10"

metrics=/var/lib/prometheus/node-exporter/tada-backup.prom
printf '# TYPE tada_backup_success_seconds gauge\ntada_backup_success_seconds %s\n' "$(date +%s)" >"$metrics.new"
chmod 644 "$metrics.new"
mv "$metrics.new" "$metrics"
restic snapshots --latest 1
