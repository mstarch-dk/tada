#!/usr/bin/env bash
# Set up the platform server: firewall, VPN, Docker, and the timers for backup,
# metrics and three checks: of the protected paths, of GitHub, and of what needs a
# person. Can be repeated. `deploy/pilot/pilot setup` runs it. Needs
# /etc/tada/pilot.env and /etc/tada/vpn-peers.conf.
#
# The private keys are made here and never leave this server: of the VPN, of the
# tunnel to the sandbox server, for the secrets (age), and for SSH to that server.
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
source "$here/../common/addresses.env"
source "$here/../common/base.sh"
source /etc/tada/pilot.env
if grep -v '^ *#' /etc/tada/vpn-peers.conf | grep -qF "$PAGES_IP/"; then
  echo "$PAGES_IP is the address of the pages of tada: give the device in vpn-peers.conf another one" >&2
  exit 1
fi

"$here/../common/packages.sh" platform
base "$PLATFORM_PRIVATE_IP" "$PLATFORM_IP"

umask 077
mkdir -p /etc/tada/ssh /etc/wireguard
[[ -s /etc/tada/age.key ]] || age-keygen -o /etc/tada/age.key 2>/dev/null
for name in worker logs; do
  [[ -s /etc/tada/ssh/$name ]] || ssh-keygen -q -t ed25519 -N '' -C "tada-$name" -f "/etc/tada/ssh/$name"
done
[[ -s /etc/wireguard/private.key ]] || wg genkey >/etc/wireguard/private.key
touch /etc/tada/ssh/known_hosts
umask 022

# People. Only the addresses of the VPN go through it.
put /etc/wireguard/wg0.conf 600 <<EOF
[Interface]
Address = $VPN_IP/24, $PAGES_IP/32
ListenPort = 51820
PrivateKey = $(cat /etc/wireguard/private.key)

$(cat /etc/tada/vpn-peers.conf)
EOF

put /etc/tada/firewall.nft < <(
  echo "define public = \"$PUBLIC_IF\""
  echo "define private = \"$PRIVATE_IF\""
  echo "define platform = $PLATFORM_IP"
  echo "define sandbox = $SANDBOX_IP"
  echo "define vpn = $VPN_IP"
  echo "define pages = $PAGES_IP"
  # Without an address it is one that nobody has.
  echo "define bootstrap = ${BOOTSTRAP_SSH_FROM:-255.255.255.255}"
  echo "define github = { $(grep -v '^#' "$here/github-addresses.txt" | paste -sd ,)${GITHUB_MORE_ADDRESSES:+,$GITHUB_MORE_ADDRESSES} }"
  cat "$here/firewall.nft"
)

# The standard ranges are too few networks for compose.yaml.
put /etc/docker/daemon.json <<'EOF'
{
  "default-address-pools": [{"base": "172.20.0.0/14", "size": 24}],
  "ipv6": false,
  "log-driver": "journald"
}
EOF

put /etc/systemd/journald.conf.d/tada.conf <<'EOF'
[Journal]
Storage=persistent
SystemMaxUse=2G
RateLimitIntervalSec=0
EOF
if has_changed /etc/systemd/journald.conf.d/tada.conf; then
  systemctl restart systemd-journald
fi

for script in secrets start backup restore audit protection github attention; do
  ln -sf "/opt/tada/deploy/pilot/platform/$script.sh" "/usr/local/sbin/tada-$script"
done

put /etc/systemd/system/tada-secrets.service <<'EOF'
[Unit]
Description=Decrypt the secrets of tada into memory
Before=docker.service
[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/usr/local/sbin/tada-secrets
[Install]
WantedBy=multi-user.target
EOF
# Services need their secrets, and the address of the VPN to listen on.
put /etc/systemd/system/docker.service.d/tada-platform.conf <<'EOF'
[Unit]
Wants=tada-secrets.service wg-quick@wg0.service network-online.target
After=tada-secrets.service wg-quick@wg0.service network-online.target
EOF

put /etc/systemd/system/tada-backup.service <<'EOF'
[Unit]
Description=Backup of tada
Wants=network-online.target
After=network-online.target docker.service
[Service]
Type=oneshot
ExecStart=/usr/local/sbin/tada-backup
TimeoutStartSec=3h
EOF
put /etc/systemd/system/tada-backup.timer <<'EOF'
[Unit]
Description=Backup of tada, every night
[Timer]
OnCalendar=*-*-* 02:30:00 UTC
Persistent=true
[Install]
WantedBy=timers.target
EOF

put /etc/systemd/system/tada-audit.service <<'EOF'
[Unit]
Description=Whether the audit log is copied
[Service]
Type=oneshot
ExecStart=/usr/local/sbin/tada-audit
EOF
put /etc/systemd/system/tada-audit.timer <<'EOF'
[Unit]
Description=Whether the audit log is copied, every 2 minutes
[Timer]
OnBootSec=2min
OnUnitActiveSec=2min
[Install]
WantedBy=timers.target
EOF

put /etc/systemd/system/tada-protection.service <<'EOF'
[Unit]
Description=Whether the rules on Forgejo and GitHub are those of the list of protected paths
Wants=network-online.target
After=network-online.target docker.service
[Service]
Type=oneshot
ExecStart=/usr/local/sbin/tada-protection
TimeoutStartSec=10min
EOF
put /etc/systemd/system/tada-protection.timer <<'EOF'
[Unit]
Description=Whether the rules on Forgejo and GitHub are those of the list, every 15 minutes
[Timer]
OnBootSec=5min
OnUnitActiveSec=15min
[Install]
WantedBy=timers.target
EOF

put /etc/systemd/system/tada-github.service <<'EOF'
[Unit]
Description=Whether integrations can use GitHub
[Service]
Type=oneshot
ExecStart=/usr/local/sbin/tada-github
EOF
put /etc/systemd/system/tada-github.timer <<'EOF'
[Unit]
Description=Whether integrations can use GitHub, every 5 minutes
[Timer]
OnBootSec=3min
OnUnitActiveSec=5min
[Install]
WantedBy=timers.target
EOF

put /etc/systemd/system/tada-attention.service <<'EOF'
[Unit]
Description=Whether tada paused a repository or blocked a tool
[Service]
Type=oneshot
ExecStart=/usr/local/sbin/tada-attention
EOF
put /etc/systemd/system/tada-attention.timer <<'EOF'
[Unit]
Description=Whether tada paused a repository or blocked a tool, every 2 minutes
[Timer]
OnBootSec=2min
OnUnitActiveSec=2min
[Install]
WantedBy=timers.target
EOF

# The journal of the sandbox server becomes part of this one. This server
# fetches it, because the sandbox server opens no connection to the platform.
put /etc/systemd/system/tada-sandbox-journal.service <<EOF
[Unit]
Description=Journal of the sandbox server
Wants=network-online.target
After=network-online.target
StartLimitIntervalSec=0
[Service]
ExecStart=/usr/bin/ssh -T -i /etc/tada/ssh/logs -o IdentitiesOnly=yes -o BatchMode=yes -o StrictHostKeyChecking=yes -o UserKnownHostsFile=/etc/tada/ssh/known_hosts -o ServerAliveInterval=30 tada-logs@$SANDBOX_IP
Restart=always
RestartSec=15
LogRateLimitIntervalSec=0
[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable --quiet --now wg-quick@wg0.service
if has_changed /etc/wireguard/wg0.conf; then wg syncconf wg0 <(wg-quick strip wg0); fi
ip address replace "$PAGES_IP/32" dev wg0 # syncconf leaves the addresses as they are
"$here/../common/tunnel.sh" platform
systemctl enable --quiet tada-secrets.service
finish
systemctl enable --quiet --now tada-backup.timer tada-audit.timer tada-protection.timer tada-github.timer tada-attention.timer
systemctl enable --quiet tada-sandbox-journal.service
[[ ! -s /etc/tada/ssh/known_hosts ]] || systemctl start tada-sandbox-journal.service
if [[ -z ${TADA_NO_START:-} && -s /etc/tada/images.env && -s /etc/tada/secrets.sops.yaml ]]; then tada-start; fi
echo "the platform server is set up"
