#!/usr/bin/env bash
# Set up the sandbox server: gVisor, the firewall, and two users whose SSH keys
# open one thing each. Can be repeated. `deploy/pilot/pilot setup` runs it.
# Needs /etc/tada/platform-keys with the public keys `worker` and `logs`, and
# /etc/tada/tunnel-peer.pub with that of the tunnel.
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
source "$here/../common/addresses.env"
source "$here/../common/versions.env"
source "$here/../common/base.sh"

"$here/../common/packages.sh" sandbox
base "$SANDBOX_PRIVATE_IP" "$SANDBOX_IP"
"$here/../common/tunnel.sh" sandbox

put /etc/tada/firewall.nft < <(
  echo "define public = \"$PUBLIC_IF\""
  echo "define private = \"$PRIVATE_IF\""
  echo "define platform = $PLATFORM_IP"
  echo "define platform_private = $PLATFORM_PRIVATE_IP"
  echo "define tunnel_port = $TUNNEL_PORT"
  cat "$here/firewall.nft"
)
touch /etc/tada/no-internet

# The log of a sandbox is the word of an agent, so it stays out of the journal.
put /etc/docker/daemon.json <<EOF
{
  "runtimes": {"runsc": {"path": "/opt/gvisor/$GVISOR_RELEASE/runsc"}},
  "ipv6": false,
  "log-driver": "json-file",
  "log-opts": {"max-size": "10m", "max-file": "3"}
}
EOF

for user in tada-worker tada-logs; do
  id "$user" >/dev/null 2>&1 || useradd --system --create-home --shell /bin/sh "$user"
done
usermod --append --groups systemd-journal tada-logs

# restrict: no shell, no forwarding. Whatever the other side asks for, it gets
# this command. The worker's key opens the socket of docker-proxy, not Docker.
key() { cat "/etc/tada/platform-keys/$1.pub"; }
put /etc/tada/keys/tada-worker <<EOF
restrict,from="$PLATFORM_IP",command="docker --host unix:///run/docker-proxy/docker.sock system dial-stdio" $(key worker)
EOF
put /etc/tada/keys/tada-logs <<EOF
restrict,from="$PLATFORM_IP",command="journalctl --follow --since=-1min --output=with-unit --quiet" $(key logs)
EOF
put /etc/ssh/sshd_config.d/20-tada-keys.conf <<'EOF'
Match User tada-worker,tada-logs
  AuthorizedKeysFile /etc/tada/keys/%u
  # Calls to Docker share one connection; the default is 10 at a time.
  MaxSessions 100
EOF
systemctl reload ssh

put /etc/tmpfiles.d/tada.conf <<'EOF'
d /run/docker-proxy 0700 tada-worker root -
EOF
systemd-tmpfiles --create /etc/tmpfiles.d/tada.conf

# The kernel says whether a container reached its own limit on memory or the
# server had none left. Docker does not (internal/dockerproxy/README.md).
install -m 755 "$here/memory-log.sh" /usr/local/sbin/tada-memory-log
put /etc/systemd/system/tada-memory-log.service <<'EOF'
[Unit]
Description=Whose memory a container used up
[Service]
ExecStart=/usr/local/sbin/tada-memory-log
Restart=always
RestartSec=5
[Install]
WantedBy=multi-user.target
EOF

finish
systemctl enable --quiet tada-memory-log.service
systemctl restart tada-memory-log.service

# Forwarders join this network, and reach the platform through it. They do not
# reach each other.
docker network inspect tada-forward >/dev/null 2>&1 || docker network create --driver bridge --ipv6=false \
  --opt com.docker.network.bridge.name=tada-forward --opt com.docker.network.bridge.enable_icc=false tada-forward >/dev/null

# For proof.sh, while the server still has the internet.
probe=$(sed -n 's/^IMAGE=//p' "$here/../proof.sh")
docker image inspect "$probe" >/dev/null 2>&1 || docker pull --quiet "$probe" >/dev/null

ln -sf /opt/tada/deploy/pilot/sandbox/start.sh /usr/local/sbin/tada-start
if [[ -s /etc/tada/images.env ]]; then tada-start; fi
echo "the sandbox server is set up"
