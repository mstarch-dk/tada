#!/usr/bin/env bash
# Write metrics that the node exporter does not have: which services of tada
# run, and what else has to raise an alert. A timer runs it every 30 seconds.
set -euo pipefail
dir=/var/lib/prometheus/node-exporter
out=$(mktemp "$dir/.tada.XXXXXX")
trap 'rm -f "$out"' EXIT

{
  echo '# HELP tada_service_up Whether the container of a service runs, and is healthy if it has a check.'
  echo '# TYPE tada_service_up gauge'
  # /etc/tada/services has the services that must run; start.sh writes it.
  while read -r service; do
    [[ -n $service ]] || continue
    id=$(docker ps --quiet --filter "label=com.docker.compose.project=tada" --filter "label=com.docker.compose.service=$service" | head -n 1)
    up=0
    if [[ -n $id ]]; then
      state=$(docker inspect --format '{{.State.Status}} {{with .State.Health}}{{.Status}}{{end}}' "$id" || true)
      case $state in "running " | "running healthy" | "running starting") up=1 ;; esac
    fi
    echo "tada_service_up{service=\"$service\"} $up"
  done < <(cat /etc/tada/services 2>/dev/null)

  # The sandbox server may reach the internet only during maintenance.
  if [[ -e /etc/tada/no-internet ]]; then
    open=0
    if timeout 3 bash -c '</dev/tcp/deb.debian.org/443' 2>/dev/null; then
      open=1
      rm -f /etc/tada/proof # it has to pass again when the server is closed
    fi
    echo '# TYPE tada_internet_open gauge'
    echo "tada_internet_open $open"
  fi

  # The most that each sandbox has used until now, with its files and what the
  # kernel keeps of files that it read. The next limits come from real runs.
  echo '# HELP tada_sandbox_memory_peak_bytes The most memory that a sandbox has used.'
  echo '# TYPE tada_sandbox_memory_peak_bytes gauge'
  while read -r id sandbox name; do
    [[ $name == *.sandbox ]] || continue
    peak=$(cat "${TADA_CGROUPS:-/sys/fs/cgroup/system.slice}/docker-$id.scope/memory.peak" 2>/dev/null) || continue # it has just ended
    echo "tada_sandbox_memory_peak_bytes{sandbox=\"$sandbox\"} $peak"
  done < <(docker ps --no-trunc --filter label=tada.sandbox.id --format '{{.ID}} {{.Label "tada.sandbox.id"}} {{.Names}}')

  # Only the platform server looks, because it is the one that connects. While the
  # tunnel works, there is a new handshake about every 2 minutes; 0: never yet.
  if [[ -s /etc/wireguard/wg-servers.conf && -d /etc/tada/ssh ]]; then
    echo '# TYPE tada_tunnel_handshake_seconds gauge'
    echo "tada_tunnel_handshake_seconds $({ wg show wg-servers latest-handshakes 2>/dev/null || true; } | awk '{t = $2} END {print t + 0}')"
  fi

  certificate=/run/tada/secrets/temporal-certificates/temporal/tls.crt
  if [[ -s $certificate ]]; then
    echo '# TYPE tada_certificate_end_seconds gauge'
    echo "tada_certificate_end_seconds{certificate=\"temporal\"} $(date -d "$(openssl x509 -enddate -noout -in "$certificate" | cut -d= -f2)" +%s)"
  fi
} >"$out"
chmod 644 "$out"
mv "$out" "$dir/tada.prom"
