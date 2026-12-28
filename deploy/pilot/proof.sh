#!/usr/bin/env bash
# The proof of ADR-0005, on the sandbox server: what can code reach from inside
# a sandbox, and what after an escape, when the firewall of this server is gone?
# Runs as root, on an idle server. `deploy/pilot/pilot proof` starts it, also
# after every change to the servers. The result is in /etc/tada/proof, and
# docker-proxy starts no sandbox without it (internal/dockerproxy/proof.go).
# Usage: proof.sh <public address of the platform server>
set -uo pipefail
rm -f /etc/tada/proof || exit 1 # so that no sandbox starts meanwhile
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
source "$here/common/addresses.env"
source /etc/tada/images.env
public=${1:?usage: $0 <public address of the platform server>}
probe=tada-proof # busybox, from the image below, which setup.sh fetches
IMAGE=alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf

# What the proof is for. If it changes meanwhile, the record does not fit.
state=$(echo "kernel $(uname -r)" && sha256sum /etc/tada/firewall.nft /etc/docker/daemon.json /etc/tada/images.env) || exit 1
failed=0
ok() { echo "ok    $*"; }
bad() { echo "FAIL  $*"; failed=1; }
cleanup() {
  nft -f /etc/tada/firewall.nft
  wg set wg-servers peer "$(cat /etc/tada/tunnel-peer.pub)" allowed-ips "$PLATFORM_IP/32"
  docker rm --force "$probe-a" "$probe-b" "$probe-forwarder" >/dev/null 2>&1
  docker network rm "$probe-a" "$probe-b" >/dev/null 2>&1
}
trap cleanup EXIT
if [[ -n $(docker ps --quiet --filter label=tada.sandbox.id) ]]; then
  echo "a sandbox runs; wait until it has ended, and start the proof again. Until it passes, no new one starts" >&2
  trap - EXIT
  exit 1
fi
docker image inspect "$IMAGE" >/dev/null 2>&1 ||
  { echo "the image of the probe is missing: run pilot setup with sandbox_maintenance = true" >&2; exit 1; }

# The same networks and settings as in internal/sandbox/docker. That package has
# a test of its own, which runs against this server too; see set-up-pilot.md.
hardening=(--cap-drop ALL --security-opt no-new-privileges --read-only --user 65532:65532 --pids-limit 256 --memory 256m)
for name in a b; do
  docker network create --internal --ipv6=false --opt com.docker.network.bridge.gateway_mode_ipv4=isolated "$probe-$name" >/dev/null || exit 1
done
docker run --detach --name "$probe-forwarder" --network "$probe-a" --network tada-forward "${hardening[@]}" --entrypoint forwarder "$TADA_IMAGE" \
  -lifetime 30m "8081=$PLATFORM_IP:8080" "3000=$PLATFORM_IP:3000" "8080=$PLATFORM_IP:8082" "8082=$PLATFORM_IP:8083" >/dev/null || exit 1
address() { docker inspect --format "{{(index .NetworkSettings.Networks \"$2\").IPAddress}}" "$1"; }
forwarder=$(address "$probe-forwarder" "$probe-a")
for name in a b; do
  docker run --detach --name "$probe-$name" --network "$probe-$name" --runtime runsc --dns 0.0.0.0 "${hardening[@]}" "$IMAGE" sleep 1800 >/dev/null || exit 1
done
other=$(address "$probe-b" "$probe-b")
inside() { timeout 20 docker exec "$probe-a" "$@" 2>&1; }

echo "== inside a sandbox"
if inside cat /proc/version | grep -qi gvisor; then ok "the kernel is gVisor"; else bad "the kernel is not gVisor"; fi
for service in 8081/healthz 3000/api/healthz 8080/healthz; do
  if inside wget -q -T 5 -O /dev/null "http://$forwarder:$service"; then ok "permitted: port $service"; else bad "does not answer: port $service"; fi
done
# agentgateway, the only way to tools. It has no open page: what answers without
# the token of a run is the refusal.
answer=$(inside wget -q -T 5 -O /dev/null "http://$forwarder:8082/mcp")
if [[ $answer == *' 401 '* ]]; then ok "permitted: port 8082, and only with the token of a run"; else bad "port 8082 does not ask for the token of a run"; fi
closed_inside() {
  if inside nc -w 3 -z "$1" "$2" >/dev/null; then bad "reaches $1 port $2"; else ok "no way to $1 port $2"; fi
}
closed_inside 1.1.1.1 443
closed_inside 169.254.169.254 80
closed_inside fe80::a9fe:a9fe%eth0 80
for port in 22 5432 7233 9000 9100 8233 3002 5556; do closed_inside "$PLATFORM_IP" "$port"; done
for port in 3000 8080 8082 8083; do closed_inside "$PLATFORM_IP" "$port"; done # not without the forwarder
for port in 22 3000 8080; do closed_inside "$PLATFORM_PRIVATE_IP" "$port"; done
closed_inside "$VPN_IP" 3000
closed_inside "$PAGES_IP" 80
closed_inside "$public" 22
for port in 22 9100; do closed_inside "$SANDBOX_IP" "$port"; done
closed_inside "$SANDBOX_PRIVATE_IP" 22
closed_inside "$(docker network inspect --format '{{(index .IPAM.Config 0).Gateway}}' tada-forward)" 22
closed_inside "$other" 80
if inside ping -c 1 -W 2 "$other" >/dev/null; then bad "reaches the sandbox of another run"; else ok "no way to another run"; fi
# "There is no such name" is an answer too, although nslookup then fails. Without
# one, Docker's own server says SERVFAIL.
if answer=$(inside nslookup "$RANDOM$RANDOM.example.com") || [[ $answer == *NXDOMAIN* ]]; then bad "somebody answers a DNS query"; else ok "no DNS"; fi

# scan <address> <ports> : prints the open TCP ports. A scan that breaks off is
# no proof, so it prints "error" then.
scan() {
  local out
  out=$(nmap -n -Pn -sT -p "$2" --min-rate 2000 --max-retries 2 --open -oG - "$1") && grep -q '^# Nmap done.*1 host up' <<<"$out" || { echo error; return; }
  grep -oE '[0-9]+/open/tcp' <<<"$out" | cut -d/ -f1 | tr '\n' ' '
}
after_escape() {
  local open address way peer
  open=$(scan "$PLATFORM_IP" 1-65535)
  if [[ $open == "3000 8080 8082 8083 " ]]; then ok "the platform server has exactly four open ports, in the tunnel"; else bad "open on the platform server, in the tunnel: $open"; fi
  open=$(scan "$PLATFORM_PRIVATE_IP" 1-65535)
  if [[ -z $open ]]; then ok "nothing on its private address, past the tunnel"; else bad "open on the private address of the platform server: $open"; fi
  # Forwarding through the platform server must not work either: over the private
  # network, and through the tunnel, whose limits on this side are gone too.
  peer=$(cat /etc/tada/tunnel-peer.pub)
  for way in private tunnel; do
    for address in "$VPN_IP" "$PAGES_IP"; do
      if [[ $way == private ]]; then
        ip route replace "$address/32" via "$PLATFORM_PRIVATE_IP" dev "$private" onlink
      else
        wg set wg-servers peer "$peer" allowed-ips "$PLATFORM_IP/32,$address/32" && ip route replace "$address/32" dev wg-servers
      fi || { bad "cannot try the way to $address over the $way"; continue; }
      open=$(scan "$address" 1-65535)
      ip route del "$address/32"
      if [[ -z $open ]]; then ok "nothing on $address, an address of the VPN, over the $way"; else bad "open on $address, an address of the VPN, over the $way: $open"; fi
    done
  done
  wg set wg-servers peer "$peer" allowed-ips "$PLATFORM_IP/32"
  open=$(scan "$public" 1-65535)
  if [[ -z $open ]]; then ok "nothing on the public address of the platform server"; else bad "open on the public address: $open"; fi
  local target
  for target in 1.1.1.1/443 1.1.1.1/80 9.9.9.9/53 1.1.1.1/22; do
    if timeout 3 bash -c "</dev/tcp/$target" 2>/dev/null; then bad "reaches $target in the internet"; else ok "no way to $target in the internet"; fi
  done
}
private=$(ip -4 -oneline address show | awk -v ip="$SANDBOX_PRIVATE_IP" '{split($4, a, "/"); if (a[1] == ip) print $2}')

echo "== on the sandbox server, with its firewall"
# Nothing on this server may open a connection to the platform by itself.
for address in "$PLATFORM_IP" "$PLATFORM_PRIVATE_IP"; do
  if timeout 3 bash -c "</dev/tcp/$address/8080" 2>/dev/null; then bad "a process of the host reaches the platform at $address"; else ok "the host opens no connection to the platform at $address"; fi
done
if runuser -u nobody -- timeout 3 bash -c '</dev/tcp/169.254.169.254/80' 2>/dev/null; then bad "a process without root reaches the metadata address"; else ok "the metadata address is only for root"; fi

echo "== after an escape: the firewall of the sandbox server is off"
nft delete table inet tada
after_escape
nft -f /etc/tada/firewall.nft

# The user data can be read after an escape, so look whether it has a secret.
if data=$(timeout 5 curl -fsS http://169.254.169.254/hetzner/v1/userdata 2>/dev/null); then
  if grep -qiE 'password|token|secret|private|key' <<<"${data//ssh_pwauth/}"; then bad "the user data looks as if it has a secret"; else ok "the user data has no secret"; fi
else
  echo "skip  this is not a server at Hetzner: no user data"
fi

if ((failed)); then
  echo "The proof FAILED. Do not let a real repository run here." >&2
  exit 1
fi
printf 'passed %s\n%s\n' "$(date -u +%FT%TZ)" "$state" >/etc/tada/proof.new
chmod 644 /etc/tada/proof.new && mv /etc/tada/proof.new /etc/tada/proof || exit 1
echo "The proof passed."
