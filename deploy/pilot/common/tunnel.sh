#!/usr/bin/env bash
# The encrypted tunnel between the two servers (ADR-0049): WireGuard over the
# private network, which Hetzner does not encrypt. Makes the key of this server,
# which never leaves it. Without the public key of the other one, which
# `deploy/pilot/pilot` brings, there is only the address, for services to listen
# on. Can be repeated: what did not change is not interrupted.
# Usage: tunnel.sh platform|sandbox   (setup.sh and `pilot tunnel` run it)
set -euo pipefail
role=${1:?platform or sandbox}
source "$(dirname "${BASH_SOURCE[0]}")/addresses.env"
own=$PLATFORM_IP other=$SANDBOX_IP
[[ $role == platform ]] || { own=$SANDBOX_IP other=$PLATFORM_IP; }

umask 077
mkdir -p /etc/wireguard /etc/tada
[[ -s /etc/wireguard/servers.key ]] || wg genkey >/etc/wireguard/servers.key
{
  echo "[Interface]"
  echo "Address = $own/32"
  # The private network takes 1450 bytes, and WireGuard needs up to 80 of them.
  echo "MTU = 1370"
  echo "PrivateKey = $(</etc/wireguard/servers.key)"
  [[ $role == platform ]] || echo "ListenPort = $TUNNEL_PORT"
  if [[ -s /etc/tada/tunnel-peer.pub ]]; then
    echo "[Peer]"
    echo "PublicKey = $(</etc/tada/tunnel-peer.pub)"
    echo "AllowedIPs = $other/32"
    # Only this side knows where the other one is, so only it can connect. The
    # messages also bring the tunnel back after a restart of the other server.
    [[ $role == sandbox ]] || printf 'Endpoint = %s\nPersistentKeepalive = 25\n' "$SANDBOX_PRIVATE_IP:$TUNNEL_PORT"
  fi
} >/etc/wireguard/wg-servers.conf.new
mv /etc/wireguard/wg-servers.conf.new /etc/wireguard/wg-servers.conf

systemctl enable --quiet --now wg-quick@wg-servers.service
wg syncconf wg-servers <(wg-quick strip wg-servers)
ip route replace "$other/32" dev wg-servers src "$own" # syncconf leaves the routes as they are
