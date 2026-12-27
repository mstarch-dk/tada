# The part of the set-up that both servers share. setup.sh sources it.
# shellcheck shell=bash

# put <file> [mode] : write standard input to the file, and remember in
# $changed whether that made a difference
changed=
put() {
  local tmp
  tmp=$(mktemp)
  cat >"$tmp"
  if ! cmp -s "$tmp" "$1"; then
    changed="$changed $1"
    mkdir -p "$(dirname "$1")"
    install -m "${2:-644}" "$tmp" "$1"
  fi
  rm -f "$tmp"
}

has_changed() { [[ " $changed " == *" $1 "* ]]; }

# base <address in the private network> <address in the tunnel>
base() {
  # The names of the interfaces depend on the type of the server.
  PUBLIC_IF=$(ip -4 route show default | awk '{for (i = 1; i < NF; i++) if ($i == "dev") print $(i + 1); exit}')
  PRIVATE_IF=$(ip -4 -oneline address show | awk -v ip="$1" '{split($4, a, "/"); if (a[1] == ip) print $2}')
  [[ -n $PUBLIC_IF && -n $PRIVATE_IF && $PUBLIC_IF != "$PRIVATE_IF" ]] ||
    { echo "no public interface, or none with the address $1" >&2; exit 1; }

  put /etc/sysctl.d/80-tada.conf <<'EOF'
# There are no rules for IPv6, so there is no IPv6.
net.ipv6.conf.all.disable_ipv6 = 1
net.ipv6.conf.default.disable_ipv6 = 1
# Every container uses one; without any left, Docker does not notice a container
# that ran out of memory (internal/sandbox/README.md).
fs.inotify.max_user_instances = 2048
EOF
  sysctl --quiet --load=/etc/sysctl.d/80-tada.conf || [[ -n ${TADA_TEST:-} ]]

  put /etc/ssh/sshd_config.d/10-tada.conf <<'EOF'
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin prohibit-password
X11Forwarding no
AllowAgentForwarding no
EOF
  if has_changed /etc/ssh/sshd_config.d/10-tada.conf; then
    mkdir -p /run/sshd
    sshd -t
    systemctl reload-or-restart ssh
  fi

  # Not nftables.service: stopping that one removes the rules of Docker too.
  put /etc/systemd/system/tada-firewall.service <<'EOF'
[Unit]
Description=Firewall of tada
DefaultDependencies=no
Before=network-pre.target docker.service
Wants=network-pre.target
After=local-fs.target

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/usr/sbin/nft -f /etc/tada/firewall.nft
ExecReload=/usr/sbin/nft -f /etc/tada/firewall.nft

[Install]
WantedBy=multi-user.target
EOF

  # A container never starts without the firewall. Ports are published on the
  # address of the tunnel.
  put /etc/systemd/system/docker.service.d/tada.conf <<'EOF'
[Unit]
Requires=tada-firewall.service
Wants=wg-quick@wg-servers.service
After=tada-firewall.service wg-quick@wg-servers.service
EOF

  put /etc/default/prometheus-node-exporter <<EOF
ARGS="--web.listen-address=$2:9100 --collector.textfile.directory=/var/lib/prometheus/node-exporter --collector.systemd --collector.systemd.unit-include=(tada-.*|docker|ssh)\\\\.(service|timer) --collector.filesystem.mount-points-exclude=^/(dev|proc|sys|run|var/lib/docker)(\$|/)"
EOF

  put /etc/systemd/system/prometheus-node-exporter.service.d/tada.conf <<'EOF'
[Unit]
After=network-online.target wg-quick@wg-servers.service
Wants=network-online.target
[Service]
Restart=always
RestartSec=5
EOF

  install -m 755 "$here/../common/metrics.sh" /usr/local/sbin/tada-metrics
  put /etc/systemd/system/tada-metrics.service <<'EOF'
[Unit]
Description=Which services of tada run
[Service]
Type=oneshot
ExecStart=/usr/local/sbin/tada-metrics
EOF
  put /etc/systemd/system/tada-metrics.timer <<'EOF'
[Unit]
Description=Which services of tada run, every 30 seconds
[Timer]
OnBootSec=30
OnUnitActiveSec=30
AccuracySec=1
[Install]
WantedBy=timers.target
EOF
}

# finish : start what base and the caller have written
finish() {
  nft --check --file /etc/tada/firewall.nft
  systemctl daemon-reload
  systemctl enable --quiet tada-firewall.service docker.service prometheus-node-exporter.service
  systemctl enable --quiet --now tada-metrics.timer
  systemctl start tada-firewall.service
  systemctl reload tada-firewall.service
  if has_changed /etc/docker/daemon.json; then systemctl restart docker; else systemctl start docker; fi
  if has_changed /etc/default/prometheus-node-exporter; then
    systemctl restart prometheus-node-exporter
  else
    systemctl start prometheus-node-exporter
  fi
}
