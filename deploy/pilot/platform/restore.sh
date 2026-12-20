#!/usr/bin/env bash
# Bring the last backup to an empty platform server, which has been set up and
# has the secrets and images, but has never started the services. Refuses when
# there is data already. docs/runbooks/restore-pilot.md has the whole procedure.
# Usage: tada-restore [snapshot]
set -euo pipefail
snapshot=${1:-latest}
tada-secrets
set -a
source /etc/tada/pilot.env
source /etc/tada/images.env
source /run/tada/env/backup.env
set +a
export RESTIC_REPOSITORY=$BACKUP_REPOSITORY RESTIC_CACHE_DIR=/var/cache/restic
cd /opt/tada/deploy/pilot/platform

for volume in postgres-data forgejo-data minio-data; do
  if docker volume inspect "tada_$volume" >/dev/null 2>&1; then
    echo "this server has data already: the volume tada_$volume" >&2
    exit 1
  fi
done

begin=$(date +%s)
step() { echo "$(($(date +%s) - begin)) s: $*"; }
work=/var/lib/tada/restore
rm -rf "$work"
mkdir -p -m 700 "$work"
trap 'rm -rf "$work"' EXIT
step "fetching the snapshot $snapshot"
restic restore "$snapshot" --quiet --host tada-platform --tag pilot --target "$work"

step "databases"
docker compose up --detach --wait --wait-timeout 300 --quiet-pull postgres >/dev/null 2>&1
docker compose run --rm --no-deps --quiet-pull postgres-databases >/dev/null
for database in tada temporal temporal_visibility forgejo dex; do
  docker compose exec --no-TTY postgres pg_restore --username postgres --exit-on-error --dbname "$database" <"$work/var/lib/tada/backup/$database.dump"
done

step "repositories and objects"
for name in forgejo-data minio-data; do
  docker compose create --quiet-pull "${name%-data}" >/dev/null 2>&1
  target=$(docker volume inspect --format '{{.Mountpoint}}' "tada_$name")
  cp -a "$work$target/." "$target/"
done

step "starting the services"
tada-start
step "done"
