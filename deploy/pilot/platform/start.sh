#!/usr/bin/env bash
# Bring the services in line with the secrets, the settings and the images of
# this server, and wait until they run. Restarts only what changed. Docker
# starts the services again after a reboot.
set -euo pipefail
cd /opt/tada/deploy/pilot/platform
set -a
source /etc/tada/pilot.env
source /etc/tada/images.env
set +a
# tada's own images come without a registry, so compose.yaml has no digest for
# them. ADR-0020 wants one everywhere.
for image in "$TADA_IMAGE" "$WORKER_IMAGE" "$MIGRATIONS_IMAGE"; do
  [[ $image =~ ^sha256:[0-9a-f]{64}$ ]] || { echo "$image is not the digest of an image" >&2; exit 1; }
done

tada-secrets
[[ -s /run/tada/env/api.env ]] || { echo "there are no secrets on this server: pilot secrets" >&2; exit 1; }

# Which services must run: all but the jobs.
docker compose config --format json | jq --raw-output '.services | to_entries[] | select(.value.restart != "no") | .key' >/etc/tada/services

docker compose up --detach --wait --wait-timeout 600 --quiet-pull --remove-orphans "$@"

# The rights in object storage. Its container sets them only when it starts, and a
# new version does not restart it.
docker compose exec --no-TTY minio sh /init.sh >/dev/null

# These read their files only when they start.
# Not `docker kill`: Docker then takes them for stopped by hand, and does not start
# them again after a reboot.
for name in prometheus alertmanager; do docker compose exec --no-TTY "$name" kill -HUP 1; done
# Dex has no signal for that. It also restarts once when this server is new.
if ! sha256sum --check --status /etc/tada/dex.sum 2>/dev/null; then
  docker compose restart dex
  sha256sum "$PWD/config/dex.yaml" >/etc/tada/dex.sum
fi
# So does agentgateway, with its configuration and its keys.
agentgateway_files() { cat ../../agentgateway/config.yaml /run/tada/secrets/mcp-keys/*.key | sha256sum; }
if [[ $(agentgateway_files) != "$(cat /etc/tada/agentgateway.sum 2>/dev/null)" ]]; then
  docker compose restart agentgateway
  agentgateway_files >/etc/tada/agentgateway.sum
fi
# Grafana takes the password of the environment only the first time.
sed -n 's/^GF_SECURITY_ADMIN_PASSWORD=//p' /run/tada/env/grafana.env |
  docker compose exec --no-TTY grafana grafana cli --homepath /usr/share/grafana admin reset-admin-password --password-from-stdin >/dev/null
systemctl start tada-metrics.service
echo "the services run"
