#!/usr/bin/env bash
# Start docker-proxy with the image of /etc/tada/images.env. Docker starts it
# again after a reboot.
set -euo pipefail
grep -qE '^TADA_IMAGE=sha256:[0-9a-f]{64}$' /etc/tada/images.env || { echo "the image is not given by its digest" >&2; exit 1; }
WORKER_USER=$(id -u tada-worker)
DOCKER_GROUP=$(getent group docker | cut -d: -f3)
export WORKER_USER DOCKER_GROUP
chmod 644 /etc/tada/images.env # docker-proxy compares it with the proof; it has no secret
echo docker-proxy >/etc/tada/services
exec docker compose --project-directory /opt/tada/deploy/pilot/sandbox --env-file /etc/tada/images.env up --detach --quiet-pull --remove-orphans
