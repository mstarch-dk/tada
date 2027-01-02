#!/usr/bin/env bash
# Rehearse the pilot with two containers that stand in for its servers: set-up,
# deployment, firewalls, VPN, the tunnel between the servers, isolation, a changed secret, alerts, the key for
# GitHub, the check of the protected paths, the tools of agents, signed definitions, backup, and restore on an empty server. It has networks and names of its own and does not
# touch the local stack. Needs about 4 GB of memory and the internet; the first
# run downloads 3 GB of images, which stay in volumes for the next one. Of tada's
# own images, only those of the last deployment stay.
#
# What it cannot show: Hetzner's Cloud Firewall, network, metadata address and
# kernel, GitHub, for which outside.py stands in, and mail that arrives.
#
# Usage: deploy/pilot/test/run.sh [quick | remove | <step>,<step>...]
# (normally run as: make pilot-test, with QUICK=1 or STEP=<step>,<step>...)
#   without arguments: every step, on new servers. After a failure the servers
#          stay, and KEEP=1 keeps them after success too.
#   steps: only these, on the servers that the last run left. This never counts
#          as a passed pilot-test. "deploy" brings your changes to the servers.
#   quick: only the steps that need no servers.
#   remove: remove the servers that were left.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../../.."
pilot=$PWD/deploy/pilot
TERRAFORM_IMAGE=hashicorp/terraform:1.17.3@sha256:6d6999dfef9c3b8c2e2b34bd13cd8c5f856b17565933d505c62add4893891a0f
PYTHON_IMAGE=python:3.13-alpine@sha256:2dafa4c95926379dcc636436837cce19e084c7c42cf65f141e011529febca06e
image_of() { sed -n "s|^ *image: *\($1[^ ]*\).*|\1|p" "$pilot/platform/compose.yaml" | head -n 1; }

# The steps in their order, each with those that it needs. A step runs only when
# those have passed. What a step leaves for a later one is on the servers or in
# $work, not in a variable: each runs in a shell of its own.
steps=(terraform rules servers private deploy tokens tunnel proof services proof-ends vpn pages between database metrics github protected tools definitions secret backup restore)
static=" terraform rules "
declare -A needs=(
  [servers]="terraform rules"
  [private]=servers
  [deploy]=private
  [tokens]=deploy
  [tunnel]=tokens
  [proof]=tokens
  [services]=proof
  [proof-ends]=proof
  [vpn]=tokens
  [pages]=vpn
  [between]=tokens
  [database]=tokens
  [metrics]=tokens
  [github]=tokens
  [protected]=vpn
  [tools]=tokens
  [definitions]=tokens
  [secret]=tools
  [backup]=vpn
  # It replaces the platform server, and with it what another failure left there.
  [restore]="tunnel proof services proof-ends vpn pages between database metrics github protected tools definitions secret backup"
)

step() { printf '\n== %s (%s s)\n' "$*" "$SECONDS"; }
fail() { echo "FAIL  $*" >&2; exit 1; }
ok() { echo "ok    $*"; }
# eventually <seconds> <what> <command>...
eventually() {
  local end=$((SECONDS + $1)) what=$2
  shift 2
  until "$@" >/dev/null 2>&1; do
    ((SECONDS < end)) || fail "$what"
    sleep 2
  done
  ok "$what"
}

# --- which steps ------------------------------------------------------------

partial=0 chosen=("${steps[@]}")
case ${1:-} in
  "") ;;
  remove) chosen=() ;;
  *)
    partial=1 chosen=()
    wanted=" ${1//,/ } "
    [[ $1 != quick ]] || wanted=$static
    for one in $wanted; do
      [[ " ${steps[*]} " == *" $one "* ]] || fail "there is no step $one. The steps: ${steps[*]}"
      [[ $one != servers && $one != private ]] || fail "$one makes new servers, which only a full run does"
    done
    for one in "${steps[@]}"; do [[ $wanted != *" $one "* ]] || chosen+=("$one"); done
    ((${#chosen[@]})) || fail "no step is chosen"
    echo "PARTIAL: only ${chosen[*]}. This does not count as a passed pilot-test."
    ;;
esac
on_servers=0
for one in "${chosen[@]}"; do [[ $static == *" $one "* ]] || on_servers=1; done

# --- two servers ------------------------------------------------------------

name=tada-pilot-test
# Settings, keys and secrets of the rehearsal, and which steps have passed.
work=${XDG_CACHE_HOME:-$HOME/.cache}/tada/pilot-test
export PILOT_DIR=$work/pilot TADA_TEST=1 SOPS_AGE_KEY_FILE=$work/pilot/operator.age.key
remove_servers() {
  docker rm --force --volumes "$name"-{platform,sandbox,outside,storage,laptop} >/dev/null 2>&1 || true
  docker network rm "$name-internet" "$name-private" >/dev/null 2>&1 || true
  rm -rf "$work"
}
diagnose() {
  docker inspect "$name-platform" >/dev/null 2>&1 || return 0
  docker exec "$name-platform" sh -c 'docker ps --all --format "{{.Names}} {{.Status}}"; systemctl --failed --no-legend; journalctl --priority warning --lines 60 --no-pager _TRANSPORT=syslog _TRANSPORT=journal _TRANSPORT=stdout' >&2 || true
}

# Addresses for examples (RFC 5737) play the internet.
internet=198.51.100
platform_public=$internet.10
wg_image=$name-platform # has wg
# server <platform|sandbox> <address in "the internet"> : an empty server
server() {
  docker rm --force "$name-$1" >/dev/null 2>&1 || true
  # Images stay for the next run; everything else of Docker is removed.
  docker run --rm --volume "$name-$1-docker:/d" --volume "$name-$1-containerd:/c" "$PYTHON_IMAGE" \
    sh -c 'rm -rf /d/containers /d/volumes /d/network /d/nuke-graph-directory.sh' >/dev/null
  docker create --privileged --cgroupns private --name "$name-$1" --hostname "tada-$1" --tmpfs /run --tmpfs /tmp \
    --volume "$name-$1-docker:/var/lib/docker" --volume "$name-$1-containerd:/var/lib/containerd" \
    --network "$name-internet" --ip "$2" "$name-$1" >/dev/null
  docker network connect --ip "10.77.0.$([[ $1 == platform ]] && echo 2 || echo 3)" "$name-private" "$name-$1"
  docker start "$name-$1" >/dev/null
  docker exec -i "$name-$1" sh -c 'mkdir -p -m 700 /root/.ssh && cat >/root/.ssh/authorized_keys' <"$work/key.pub"
  docker exec "$name-$1" sh -c 'until systemctl is-system-running 2>/dev/null | grep -qE "running|degraded"; do sleep 1; done'
  # containerd still knows the containers that were removed above, and keeps
  # every image that one of them used.
  # shellcheck disable=SC2016
  docker exec "$name-$1" sh -c '[ -z "$(docker ps --all --quiet)" ] || exit 1
    for what in containers leases; do
      ctr --namespace moby $what ls --quiet | xargs --no-run-if-empty ctr --namespace moby $what rm || exit 1
    done' >/dev/null || echo "NOTE  containers of earlier runs are left on the $1 server" >&2
}
on() {
  local server=$1
  shift
  docker exec -i "$name-$server" "$@"
}
tada() { "$pilot/pilot" "$@"; }
# forget_images <version> : remove tada's images of other versions, which earlier
# runs left in the volumes. The downloaded images stay.
forget_images() {
  local s
  for s in platform sandbox; do
    # shellcheck disable=SC2016
    on "$s" sh -c 'docker image ls --format "{{.Repository}}:{{.Tag}}" | grep -E "^tada(-worker|-migrations)?:" | grep -v ":$1\$" |
      xargs --no-run-if-empty docker image rm >/dev/null && docker image prune --force >/dev/null' sh "$1" ||
      echo "NOTE  old images of tada are left on the $s server" >&2
  done
}

# --- what several steps use -------------------------------------------------

secret() { "$SOPS" set "$PILOT_DIR/secrets.sops.yaml" "$1" "\"$2\""; }
# new_app_key <name> : a key as GitHub gives it out, brought into the file as the runbook says
new_app_key() {
  openssl genrsa -traditional -out "$work/$1.pem" 2048 2>/dev/null
  jq -Rs . "$work/$1.pem" | "$SOPS" set --value-stdin "$PILOT_DIR/secrets.sops.yaml" '["github_app"]["private.pem"]'
}
# app_keys <name>... : the keys that GitHub takes from now on
app_keys() { for k in "$@"; do openssl rsa -in "$work/$k.pem" -noout -modulus; done | docker exec -i "$name-outside" sh -c 'cat >/keys'; }
# The test knows the keys of the servers. A person compares them.
known() { for s in platform sandbox; do echo "tada-$s $(on "$s" cat /etc/ssh/ssh_host_ed25519_key.pub)"; done >"$PILOT_DIR/known_hosts"; }
# Stands in for the Cloud Firewall: no way out of the sandbox server.
no_internet() {
  local public # Docker does not say which one is eth0
  public=$(on sandbox ip -4 -oneline address show | awk -v ip="$internet.11/24" '$4 == ip {print $2}')
  [[ -n $public ]] || fail "the sandbox server has no public interface"
  on sandbox nft -f - <<EOF
table inet cloud {
  chain out { type filter hook output priority 0; oifname "$public" ct state new drop; }
  chain through { type filter hook forward priority 0; oifname "$public" ct state new drop; }
}
EOF
}
# ask <arguments of docker> : what orchestrator-worker would get from docker-proxy
ask() { on platform docker exec tada-orchestrator-worker-1 docker --host ssh://tada-worker@10.79.0.3 "$@" 2>&1; }
net=tada.tada.rehearsal.net
create_net() {
  ask network create --internal --ipv6=false --opt com.docker.network.bridge.gateway_mode_ipv4=isolated --opt com.docker.network.bridge.gateway_mode_ipv6=isolated \
    --label tada.sandbox.namespace=tada --label tada.sandbox.id=rehearsal "$net"
}
ready() { ask network ls --quiet --filter name=tada.proof --filter label=tada.sandbox.namespace=tada; }
permitted() { # permitted <when>
  local answer
  answer=$(ready) && answer=$(create_net) || fail "no sandbox can start $1: $answer"
  ask network rm "$net" >/dev/null || true # the worker removes it too, as left over
  ok "sandboxes can start $1"
}
refused() { # refused <when> <reason> : the first part of every sandbox, and the question at the start of a run
  local answer question
  for question in create_net ready; do
    if answer=$("$question"); then fail "a sandbox can start $1"; fi
    [[ $answer == *"has not passed the proof"*"$2"* ]] || fail "$question $1: $answer"
  done
  ok "no sandbox can start $1"
}
no_record() { on sandbox test ! -e /etc/tada/proof; }
visit() { on laptop curl -fsS --max-time 5 -o /dev/null "http://10.78.0.1:$1"; }
page() { on laptop curl -fsS --max-time 5 -o /dev/null "http://10.78.0.254/$1"; }
# scan <address> : the open TCP ports, from the laptop
scan() { on laptop nmap -n -Pn -sT -p- --min-rate 2000 --max-retries 2 --open -oG - "$1" | grep -oE '[0-9]+/open/tcp' | tr '\n' ' '; }
inside() { # inside <container> <command> : in the network of a container
  local pid
  pid=$(on platform docker inspect --format '{{.State.Pid}}' "tada-$1-1")
  shift
  on platform nsenter --net="/proc/$pid/ns/net" "$@"
}
# query <service> <sql> : with the login that this service has
query() {
  local url network=$1-postgres
  url=$(on platform sed -n 's/^DATABASE_URL=//p' "/run/tada/env/$1.env")
  case $1 in model-gateway) network=gateway-postgres ;; integrations) network=integrations-postgres ;; orchestrator-worker) network=worker-postgres ;; audit-copier) network=audit-postgres ;; mcp-gateway) network=mcp-postgres ;; backlog-tools) network=tools-postgres ;; esac
  on platform docker run --rm --network "tada_$network" "$(image_of pgvector/pgvector)" psql "${3:-$url}" --no-psqlrc --set ON_ERROR_STOP=1 -qtAc "$2" 2>&1
}
run_psql() { on platform docker exec -i tada-postgres-1 psql -U postgres -d tada -qtAc "$1"; }
event() { query api "INSERT INTO events (type, service, data) VALUES ('test.event', 'api', '{\"mark\": \"$1\"}')" >/dev/null || fail "api cannot add an event"; }
# copied <mark> : the mark is in a copy
copied() { on platform sh -c 'docker exec tada-minio-1 mc ls --recursive --json local/audit-log | jq -r "\"local/audit-log/\" + .key" | xargs docker exec tada-minio-1 mc cat' | grep "$1" >/dev/null; }
verify() { on platform docker exec tada-audit-copier-1 audit-copier verify; }
locked() { # the administrator of MinIO, without the special request
  local key answer
  key=$(on platform docker exec tada-minio-1 mc ls --recursive --json local/audit-log | jq -r .key | head -n 1)
  answer=$(on platform docker exec tada-minio-1 mc rm --versions --force "local/audit-log/$key" 2>&1) && fail "a copy can be deleted"
  [[ $answer == *"WORM protected"* ]] || fail "deleting a copy: $answer"
  answer=$(on platform docker exec tada-minio-1 mc rm --versions --force --bypass "local/audit-log/$key" 2>&1) && fail "the administrator can delete a copy with a special request"
  [[ $answer == *"WORM protected"* ]] || fail "deleting a copy with a special request: $answer"
  ok "a copy cannot be deleted, not even by the administrator with a special request"
}
metric() { on platform docker exec tada-prometheus-1 wget -qO- "http://127.0.0.1:9090/api/v1/query?query=$1"; }
firing() { on platform docker exec tada-alertmanager-1 wget -qO- http://127.0.0.1:9093/api/v2/alerts | jq -e --arg n "$1" --arg s "$2" 'any(.[]; .labels.alertname == $n and (.labels.service // "") == $s)'; }
all_run() {
  on platform sh -c 'for s in $(cat /etc/tada/services); do
    state=$(docker inspect --format "{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}" "tada-$s-1") || exit 1
    case $state in "running " | "running healthy") ;; *) exit 1 ;; esac
  done'
}
# pause_timer <unit> : while a step runs the same script by hand; both write the same file
pause_timer() {
  on platform systemctl stop "$1.timer"
  eventually 160 "the timer of $1 is paused" sh -c "docker exec $name-platform systemctl show --property ActiveState --value $1.service | grep -qvE 'ing\$'"
}
# new_token : a token of tada-run-admin that may make and delete its repositories
new_token() { on platform docker exec --user git tada-forgejo-1 forgejo admin user generate-access-token --username tada-run-admin --token-name "rehearsal-$(date +%s%N)" --scopes write:user,write:repository --raw; }
# forget <repository> : when a step makes it again
forget() {
  local status
  status=$(on laptop curl -sS -o /dev/null -w '%{http_code}' -X DELETE -H "Authorization: token $(new_token)" "http://10.78.0.1:3000/api/v1/repos/tada-run-admin/$1")
  [[ $status == 204 || $status == 404 ]] || fail "cannot delete the repository $1 of an earlier start: $status"
}
# mend : undo what a step that failed in its middle left changed, so that
# another step can start
mend() {
  on sandbox sh -c 'if [ -e /root/firewall.nft ]; then cat /root/firewall.nft >/etc/tada/firewall.nft && rm /root/firewall.nft; fi'
  on sandbox nft list table inet cloud >/dev/null 2>&1 || no_internet
  local k keys=()
  for k in first second; do [[ ! -s $work/$k.pem ]] || keys+=("$k"); done
  app_keys "${keys[@]}"
  # shellcheck disable=SC2016
  on platform sh -c '[ -s /run/tada/env/api.env ] || systemctl restart tada-secrets; systemctl start docker
    for s in $(cat /etc/tada/services); do docker start "tada-$s-1"; done
    docker exec tada-minio-1 mc admin user enable local audit-copier' >/dev/null
  on platform systemctl start tada-github.timer tada-protection.timer tada-attention.timer
  eventually 240 "every service runs" all_run
}

# --- the steps --------------------------------------------------------------
# Their bodies are not indented, because of the files in them.

step_terraform() {
step "Terraform, without credentials"
docker run --rm --volume "$pilot/terraform:/code:ro" --workdir /code --env TF_DATA_DIR=/tmp/data --entrypoint sh "$TERRAFORM_IMAGE" -c \
  'terraform init -backend=false -input=false -lockfile=readonly >/dev/null && terraform fmt -check -recursive && terraform validate -no-color && terraform test -no-color'
}

step_rules() {
step "The rules for alerts, and the configuration of the telemetry"
docker run --rm --volume "$pilot/platform/config:/config:ro" --workdir /config --entrypoint sh "$(image_of prom/prometheus)" -c \
  'promtool check config --syntax-only prometheus.yaml && promtool check rules alerts.yaml && promtool test rules alerts-test.yaml'
docker run --rm --volume "$pilot/platform/config:/config:ro" --entrypoint amtool "$(image_of prom/alertmanager)" check-config /config/alertmanager.yaml
docker run --rm --volume "$pilot/platform/config:/config:ro" "$(image_of grafana/alloy)" validate /config/alloy.alloy
}

step_servers() {
step "Two empty servers"
# Not an error: the ranges change at any time, and GitHubUnusable notices what matters.
listed=$(grep -v '^#' "$pilot/platform/github-addresses.txt")
if now=$(curl -fsS --max-time 20 https://api.github.com/meta | jq -r '.git + .api | unique[] | select(contains(":") | not)'); then
  [[ $now == "$listed" ]] || echo "NOTE  GitHub has other addresses now: make platform/github-addresses.txt again"
fi
if [[ -s $work/worktree ]]; then echo "removing the servers that $(<"$work/worktree") left"; fi
remove_servers
mkdir -p "$(dirname "$work")"
mkdir -m 700 "$work"
echo "$PWD" >"$work/worktree"
for role in platform sandbox; do
  docker build --quiet --build-arg "ROLE=$role" --tag "$name-$role" --file "$pilot/test/server.Dockerfile" "$pilot" >/dev/null
done
eventually 20 "no old networks" sh -c "! docker network ls --format '{{.Name}}' | grep '^$name-' | xargs --no-run-if-empty docker network rm 2>&1 | grep -q ."
docker network create --subnet "$internet.0/24" "$name-internet" >/dev/null
docker network create --internal --subnet 10.77.0.0/24 "$name-private" >/dev/null
ssh-keygen -q -t ed25519 -N '' -f "$work/key"
docker run --detach --name "$name-outside" --network "$name-internet" --ip "$internet.50" \
  --volume "$pilot/test/outside.py:/outside.py:ro" "$PYTHON_IMAGE" python /outside.py >/dev/null
docker run --detach --name "$name-storage" --network "$name-internet" --ip "$internet.60" \
  --env MINIO_ROOT_USER=backup --env MINIO_ROOT_PASSWORD=backup-test "$(image_of pgsty/silo)" server --address :443 /data >/dev/null
server platform "$platform_public"
server sandbox "$internet.11"
docker inspect --format "{{.Id}}" "$name-sandbox" >"$work/id"
}

step_private() {
step "The private directory, with new secrets"
tada init
grep -qE 'BEGIN PRIVATE|BEGIN CERT|set-me' "$PILOT_DIR"/{secrets,operator}.sops.yaml && fail "a secret is readable in the encrypted file"
ok "the secrets are encrypted"
secret '["alerts"]["smtp_password"]' test
secret '["alerts"]["heartbeat_url"]' "http://$internet.50:443/"
secret '["backup"]["s3_access_key"]' backup
secret '["backup"]["s3_secret_key"]' backup-test
secret '["protection"]["github_token"]' test
new_app_key first
app_keys first
docker run --rm "$wg_image" wg genkey >"$work/laptop.key"
printf '[Peer]\nPublicKey = %s\nAllowedIPs = 10.78.0.2/32\n' "$(docker run --rm -i "$wg_image" wg pubkey <"$work/laptop.key")" >"$PILOT_DIR/vpn-peers.conf"
cat >"$PILOT_DIR/pilot.env" <<EOF
PLATFORM_ADDRESS=$platform_public
BOOTSTRAP_SSH_FROM=$internet.1
FIRST_ADMIN=github:1
ALERT_SMTP_HOST=$internet.50
ALERT_SMTP_USER=test
ALERT_FROM=tada@example.com
ALERT_TO=me@example.com
BACKUP_REPOSITORY=s3:http://$internet.60:443/backup
GITHUB_API_URL=http://$internet.50:443
GITHUB_APP_ID=rehearsal-app
GITHUB_APP_INSTALLATION=7
GITHUB_MORE_ADDRESSES=$internet.50
FORGEJO_OWNER=owner
EOF
printf '  IdentityFile %s\n  IdentitiesOnly yes\n' "$work/key" >"$PILOT_DIR/ssh_config.local"
known
}

step_deploy() {
step "Set-up, and deployment"
if ((partial)); then on sandbox nft delete table inet cloud 2>/dev/null || true; fi # sandbox_maintenance = true
tada setup
tada secrets
tada deploy
ok "all services run"
forget_images "$(git rev-parse --short=12 HEAD)"
no_internet
}

step_tokens() {
step "The users and tokens of tada in Forgejo"
tada forgejo-tokens
eventually 60 "orchestrator-worker reaches the sandbox server over SSH, and has gVisor" \
  sh -c "docker exec $name-platform docker logs tada-orchestrator-worker-1 2>&1 | grep -q 'sandboxes with the runtime runsc'"
on platform docker exec tada-orchestrator-worker-1 git --version >/dev/null || fail "the worker has no git"
# The key of the worker opens the socket of docker-proxy and nothing else.
answer=$(on platform ssh -T -i /etc/tada/ssh/worker -o UserKnownHostsFile=/etc/tada/ssh/known_hosts tada-worker@10.79.0.3 id </dev/null 2>&1 || true)
[[ $answer != *uid=* ]] || fail "the key of the worker runs other commands"
ok "the key of the worker runs no other command"
if on platform docker exec tada-orchestrator-worker-1 docker --host ssh://tada-worker@10.79.0.3 run --rm -v /:/host alpine true >/dev/null 2>&1; then
  fail "the worker may mount the disk of the sandbox server"
fi
ok "docker-proxy refuses a container with the disk of the host"
}

step_tunnel() {
step "The tunnel between the servers"
# What a sandbox sends to the platform, as the network of Hetzner would see it.
text=readable-$(date +%s)
address=$(on sandbox ip -4 -oneline address show | awk '$4 ~ "^10.77.0.3/" {print $2}')
for one in 1 2 3 4 5 6; do
  sleep 1
  on sandbox docker run --rm --network tada-forward "$(sed -n 's/^IMAGE=//p' "$pilot/proof.sh")" wget -q -T 5 -O /dev/null "http://10.79.0.2:3000/api/healthz?$text" || echo "request $one failed" >&2
done &
seen=$(docker run --rm --network "container:$name-sandbox" --cap-drop ALL --cap-add NET_RAW --volume "$pilot/test/sniff.py:/sniff.py:ro" "$PYTHON_IMAGE" python /sniff.py 12 "$text")
wait $!
grep -q '^wg-servers [0-9]* readable$' <<<"$seen" || fail "the test does not see the request in the tunnel: $seen"
grep -q "^$address [0-9]* unreadable\$" <<<"$seen" || fail "the request is readable on the private network, or nothing passed there: $seen"
ok "the private network carries the requests of sandboxes only encrypted"
handshake() { on platform tada-metrics && on platform sed -n 's/^tada_tunnel_handshake_seconds //p' /var/lib/prometheus/node-exporter/tada.prom; }
(($(date +%s) - $(handshake) < 200)) || fail "the metric does not show the last handshake: $(handshake)"
ok "a metric shows when the servers last heard from each other"
on sandbox systemctl stop wg-quick@wg-servers
if on platform ping -q -c 1 -w 3 10.79.0.3 >/dev/null; then fail "the servers reach each other without the tunnel"; fi
on sandbox systemctl start wg-quick@wg-servers
eventually 60 "the tunnel comes back by itself after a restart of the sandbox server's end" ask version
on platform systemctl restart wg-quick@wg-servers
eventually 60 "and of the platform's end" ask version
key() { on "$1" sh -c 'wg pubkey </etc/wireguard/servers.key'; }
old="$(key platform) $(key sandbox)"
tada tunnel new
[[ $(key platform) != "${old% *}" && $(key sandbox) != "${old#* }" ]] || fail "a server keeps its old key"
[[ $(on platform wg show wg-servers peers) == "$(key sandbox)" && $(on sandbox wg show wg-servers peers) == "$(key platform)" ]] || fail "another key is still accepted"
eventually 60 "orchestrator-worker reaches the sandbox server with new keys" ask version
eventually 60 "and Prometheus its metrics" on platform curl -fsS -o /dev/null http://10.79.0.3:9100/metrics
}

step_proof() {
step "The proof of ADR-0005"
if ((partial)); then on sandbox rm -f /etc/tada/proof; fi
refused "before the proof" "no record"
tada proof
permitted "after the proof"
on sandbox cp /etc/tada/proof /root/proof # for the steps that end it, and for the restore
}

step_services() {
step "A product with a service, whose image no sandbox can fetch"
if ((partial)); then on sandbox cp /root/proof /etc/tada/proof; fi
local environment=go-postgres-ledger image snapshot label answer row
image=$(sed -n 's/^ *image: //p' "definitions/environments/$environment.yaml")
[[ $image == *@sha256:* && $image != *$'\n'* ]] || fail "the environment $environment does not have one service: $image"
snapshot=tada-environment:$environment-rehearsal
# What the steps for an update and for a new product ask.
environments() { on platform docker exec tada-orchestrator-worker-1 orchestrator-worker environments 2>&1; }
lacks_image() { # lacks_image <when>
  if answer=$(environments); then fail "nobody notices that the image of a service is missing $1: $answer"; fi
  [[ $answer == *"MISSING  acme/$environment: the image of the service postgres. Run: pilot ship $image"* ]] || fail "the check of the environments $1: $answer"
  ok "tada names the missing image and the command $1"
}
# start_service : as the worker starts the service of a run
start_service() {
  local status=0
  create_net >/dev/null || return
  ask run --rm --name tada.tada.rehearsal.sidecar-postgres --label tada.sandbox.namespace=tada --label tada.sandbox.id=rehearsal \
    --cap-drop ALL --security-opt no-new-privileges --read-only --restart no --no-healthcheck --log-driver local --log-opt max-size=1m --log-opt max-file=2 \
    --runtime runsc --user 70:70 --cpus 1 --memory 128m --memory-swap 128m --pids-limit 64 --network "$net" --dns 0.0.0.0 --dns-search . \
    --entrypoint postgres "$image" --version || status=1
  ask network rm "$net" >/dev/null || true
  return "$status"
}
# The volumes keep images of earlier runs.
on sandbox sh -c 'docker image rm --force "$@" >/dev/null 2>&1 || true' sh "$snapshot" "$image"
run_psql "DELETE FROM repositories WHERE staging_name = 'rehearsal/services'" >/dev/null
run_psql "INSERT INTO repositories (staging_name, product_name) VALUES ('rehearsal/services', 'acme/$environment')" >/dev/null

lacks_image "before it was sent"
[[ $answer == *"MISSING  acme/$environment: the snapshot"* ]] || fail "the check does not see that the snapshot is missing: $answer"
if answer=$(ask pull "$image"); then fail "the worker can fetch an image"; fi
[[ $answer == *docker-proxy*"not allowed"* ]] || fail "docker-proxy, asked to fetch an image: $answer"
if answer=$(start_service); then fail "a service starts without its image: $answer"; fi
if on sandbox timeout 20 docker pull --quiet "$image" >/dev/null 2>&1; then fail "the sandbox server can fetch an image"; fi
ok "nothing fetches it: not docker-proxy, and not the server itself"

label=$(go run ./deploy/pilot/test/description "$environment")
# Without the label of the latest snapshot: the local stack would take it for its own.
docker build --quiet --label "tada.environment.snapshot=$label" --tag "$snapshot" - >/dev/null <<<"FROM $(sed -n 's/^IMAGE=//p' "$pilot/proof.sh")"
tada ship "$snapshot" || fail "the snapshot does not arrive"
[[ $(tada ship "$snapshot") == *"$image is there already"* ]] || fail "the image of the service is sent again"
docker image rm "$snapshot" >/dev/null
on sandbox sh -c 'id=$(docker create "$1" true) && docker commit --change "LABEL tada.environment.latest=$2" "$id" "$1" >/dev/null && docker rm "$id" >/dev/null' sh "$snapshot" "$environment"
answer=$(environments) || true
row=$(grep "acme/$environment" <<<"$answer" || true)
[[ $row == "ok "*"the images of 1 services" ]] || fail "the check after the snapshot was sent: $answer"
ok "pilot ship brings the image of the service with the snapshot, and the server stays closed"
answer=$(start_service) || fail "the service does not start: $answer"
[[ $answer == *"postgres (PostgreSQL)"* ]] || fail "the service does not start: $answer"
ok "the service starts under gVisor, by the checksum of the environment"

on sandbox docker image rm "$image" >/dev/null
lacks_image "when only the image is gone"
tada ship "$image"
[[ $(environments || true) == *"ok       acme/$environment"* ]] || fail "the image that was sent alone is not found"
ok "the image can be sent alone"
run_psql "DELETE FROM repositories WHERE staging_name = 'rehearsal/services'" >/dev/null
on sandbox docker image rm "$snapshot" >/dev/null
}

step_proof_ends() {
step "The proof counts only for the server as it was"
if ((partial)); then on sandbox cp /root/proof /etc/tada/proof; fi
on sandbox sh -c 'cp /etc/tada/firewall.nft /root/firewall.nft && echo "# another rule" >>/etc/tada/firewall.nft'
refused "after a change of the firewall" "firewall.nft has changed"
on sandbox sh -c 'cat /root/firewall.nft >/etc/tada/firewall.nft && rm /root/firewall.nft'
on sandbox systemctl restart docker
eventually 60 "docker-proxy runs again after a restart of Docker" ready
permitted "after a restart, with the same proof"
on sandbox nft delete table inet cloud # sandbox_maintenance = true
eventually 60 "a way to the internet ends the proof" no_record
no_internet
refused "after the server was open" "no record"
}

step_vpn() {
step "From the internet, and over the VPN"
key=$(on platform sh -c 'wg pubkey </etc/wireguard/private.key')
docker rm --force "$name-laptop" >/dev/null 2>&1 || true
docker run --detach --privileged --name "$name-laptop" --network "$name-internet" --ip "$internet.70" --entrypoint sleep "$wg_image" infinity >/dev/null
[[ $(scan "$internet.50") == "443/open/tcp 587/open/tcp " ]] || fail "the scan does not find the ports that are open"
open=$(scan "$platform_public" || true)
[[ -z $open ]] || fail "open on the public address of the platform server: $open"
ok "no TCP port answers on the public address"
on laptop bash -c "umask 077; cat >/etc/wireguard/wg0.conf; wg-quick up wg0 2>/dev/null" <<EOF
[Interface]
Address = 10.78.0.2/24
PrivateKey = $(<"$work/laptop.key")
[Peer]
PublicKey = $key
Endpoint = $platform_public:51820
AllowedIPs = 10.78.0.0/24
EOF
eventually 20 "VPN: tada" page healthz
eventually 5 "VPN: Dex" visit 5556/dex/.well-known/openid-configuration
eventually 5 "VPN: Forgejo" visit 3000/api/healthz
eventually 5 "VPN: Grafana" visit 3002/api/health
eventually 5 "VPN: Temporal's UI" visit 8233/healthz
location=$(on laptop curl -sS -o /dev/null -w '%{redirect_url}' 'http://10.78.0.1:5556/dex/auth/github?client_id=tada&response_type=code&scope=openid&redirect_uri=/dex/device/callback')
[[ $location == *github.com/login/oauth* || $location == *state=* ]] || fail "Dex does not lead to GitHub: $location"
ok "the login leads to GitHub"
on laptop ssh-keyscan -T 5 10.78.0.1 2>/dev/null | grep -q ed25519 || fail "no SSH over the VPN"
ok "VPN: SSH"
for address in 10.77.0.3 10.79.0.3; do
  if on laptop timeout 3 bash -c "</dev/tcp/$address/22" 2>/dev/null; then fail "the VPN leads to the sandbox server, $address"; fi
done
ok "the VPN does not lead to the sandbox server"
}

step_pages() {
step "The pages, at an address of their own"
local pages=http://10.78.0.254 token jar script answer started
# SSH answers on every address of the server; a browser cannot use it.
open=$(scan 10.78.0.254 || true)
[[ $open == "22/open/tcp 80/open/tcp " ]] || fail "open on the address of the pages: $open"
ok "only api answers at the address of the pages"
if visit 8080/healthz 2>/dev/null; then fail "api also answers at the address of the others"; fi
ok "api does not answer at the address of the others"
script=$(on laptop curl -fsS "$pages/")
script=$(grep -oE -m 1 '/assets/[^"]+\.js' <<<"$script")
[[ -n $script ]] || fail "the page has no script"
[[ $(on laptop curl -fsS -o /dev/null -w '%{content_type}' "$pages$script") == *javascript* ]] || fail "the script of the page does not load"
ok "the page and its script load"

# The login, up to GitHub.
answer=$(on laptop curl -sS -o /dev/null -w '%{redirect_url}' "$pages/auth/login")
[[ $answer == http://10.78.0.1:5556/dex/auth\?*"redirect_uri=http%3A%2F%2F10.78.0.254%2Fauth%2Fcallback"* ]] || fail "the login of the pages leads to: $answer"
for _ in 1 2 3; do # one by one, so that nothing asks GitHub itself
  [[ $answer == http://10.78.0.1:5556/* ]] || break
  answer=$(on laptop curl -sS --max-time 5 -o /dev/null -w '%{redirect_url}' "$answer")
done
[[ $answer == https://github.com/login/oauth/* ]] || fail "Dex does not lead from the pages to GitHub: $answer"
ok "the login of the pages leads to GitHub"
answer=$(on laptop curl -sS -L -o /dev/null -w '%{http_code}' 'http://10.78.0.1:5556/dex/auth/github?client_id=tada&response_type=code&scope=openid&redirect_uri=http://10.78.0.1:3000/auth/callback')
[[ $answer == 400 ]] || fail "Dex sends a login to another address: $answer"
ok "Dex sends a login to no other address"

# A session, as after a login: the rehearsal has no account at GitHub.
token=$(openssl rand -hex 32)
run_psql "WITH person AS (
  INSERT INTO people (issuer, subject, login) VALUES ('http://10.78.0.1:5556/dex', 'rehearsal', 'rehearsal')
  ON CONFLICT (issuer, subject) DO UPDATE SET login = 'rehearsal' RETURNING id
), role AS (INSERT INTO role_bindings (person_id, role) SELECT id, 'viewer' FROM person ON CONFLICT DO NOTHING)
INSERT INTO sessions (token_sha256, person_id) SELECT sha256('$token'), id FROM person" >/dev/null
# jar <address> : what a browser keeps after a login there. Like a browser, curl
# looks at the host of a cookie and not at its port.
jar() { printf '#HttpOnly_%s\tFALSE\t/\tFALSE\t0\ttada_session\t%s\n' "$1" "$token" | on laptop sh -c 'cat >/tmp/jar'; }
# sent <address> : whether the cookie goes along. Without a request, the answer
# would be no for the wrong reason.
sent() {
  local said
  said=$(on laptop curl -sv --max-time 10 -o /dev/null -b /tmp/jar "$1" 2>&1 || true)
  grep -q '^> GET ' <<<"$said" || fail "no request to $1: $said"
  grep -qi '^> cookie:.*tada_session' <<<"$said"
}
caller() { on laptop curl -sS -b /tmp/jar -H 'Content-Type: application/json' -d '{}' -w '\n%{http_code}' "$@" "$pages/tada.v1.SessionService/GetCaller"; }
jar 10.78.0.254
answer=$(caller -H "Origin: $pages")
[[ $answer == *rehearsal*"$pages"*200 ]] || fail "the session does not work on the pages: $answer"
sent "$pages/" || fail "the test does not see the cookie"
ok "the session works on the pages"
for port in 3000 3002 5556 8233; do
  if sent "http://10.78.0.1:$port/"; then fail "port $port of the others gets the session"; fi
done
answer=$(caller -H 'Origin: http://10.78.0.1:3000')
[[ $answer == *403 && $answer != *'"login"'* ]] || fail "a page of Forgejo can use the session: $answer"
ok "no other service gets the session, and a page of one cannot use it"
jar 10.78.0.1
sent http://10.78.0.1:3000/ || fail "the test would not notice a shared address"
ok "at a shared address, it would"
run_psql "DELETE FROM sessions USING people WHERE id = person_id AND subject = 'rehearsal'; DELETE FROM role_bindings USING people WHERE id = person_id AND subject = 'rehearsal'; DELETE FROM people WHERE subject = 'rehearsal'" >/dev/null

# As on a server from before the pages: the VPN runs, without this address.
on platform ip address del 10.78.0.254/32 dev wg0
if page healthz 2>/dev/null; then fail "the pages answer without their address"; fi
on platform /opt/tada/deploy/pilot/platform/setup.sh >/dev/null
eventually 30 "set-up adds the address while the VPN runs" page healthz
on platform systemctl restart wg-quick@wg0
eventually 60 "the VPN has the address after a restart" page healthz
dex_started() { on platform docker inspect --format '{{.State.StartedAt}}' tada-dex-1; }
started=$(dex_started)
on platform tada-start >/dev/null
[[ $(dex_started) == "$started" ]] || fail "Dex restarts without a reason"
on platform sh -c 'echo "# another line" >>/opt/tada/deploy/pilot/platform/config/dex.yaml && tada-start' >/dev/null
[[ $(dex_started) != "$started" ]] || fail "Dex does not restart with a changed file"
on platform sh -c 'sed -i "\$d" /opt/tada/deploy/pilot/platform/config/dex.yaml && tada-start' >/dev/null
eventually 30 "Dex restarts only with a changed file" visit 5556/dex/.well-known/openid-configuration

# The evidence on the page of a run. The storage keeps running when a new version
# arrives, so it still has the rights of the old one.
report=artifacts/rehearsal/gates/report.json
echo '{}' | on platform docker exec -i tada-minio-1 mc pipe --quiet "local/$report" >/dev/null
as_api() { # with the key that api has
  on platform sh -c "docker exec --env \"MC_HOST_api=http://api:\$(sed -n 's/^S3_SECRET_KEY=//p' /run/tada/env/api.env)@127.0.0.1:9000\" tada-minio-1 mc cat api/$report"
}
as_api >/dev/null || fail "api cannot read the report of a gate"
echo '{"Version": "2012-10-17", "Statement": [{"Effect": "Allow", "Action": ["s3:GetObject"], "Resource": ["arn:aws:s3:::artifacts/changes/*"]}]}' |
  on platform docker exec -i tada-minio-1 mc admin policy create local api /dev/stdin >/dev/null
if as_api >/dev/null 2>&1; then fail "the test cannot take the right away"; fi
on platform tada-start >/dev/null
eventually 20 "a new version brings its rights in object storage" as_api
}

step_between() {
step "Between the services"
address() { on platform docker inspect --format '{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}' "tada-$1-1"; }
# Every service tries every address of every other one; only the list may open.
clients=()
for client in api model-gateway forgejo minio package-mirror dex grafana temporal-ui audit-copier integrations agentgateway mcp-gateway backlog-tools; do
  ( # each client by itself: a closed port takes a second
    for target in postgres:5432 temporal:7233 minio:9000 forgejo:3000 dex:5556 prometheus:9090 loki:3100 alertmanager:9093 mcp-gateway:8080 backlog-tools:8080; do
      server=${target%:*} port=${target#*:} reached=no
      [[ $client != "$server" ]] || continue
      for ip in $(address "$server"); do
        if inside "$client" timeout 1 bash -c "</dev/tcp/$ip/$port" 2>/dev/null; then reached=yes; fi
      done
      want=no
      case "$client $server" in
        # A network of Docker has no direction. mcp-gateway decides only for who has
        # hook.key, and step_tools looks that backlog-tools does not.
        "backlog-tools mcp-gateway") want=yes ;;
        "api postgres" | "api dex" | "api minio" | "model-gateway postgres" | "forgejo postgres" | "dex postgres" | "grafana prometheus" | "grafana loki" | "temporal-ui temporal" | "audit-copier postgres" | "audit-copier minio" | "integrations postgres" | "integrations forgejo" | "agentgateway mcp-gateway" | "agentgateway backlog-tools" | "mcp-gateway postgres" | "mcp-gateway backlog-tools" | "backlog-tools postgres") want=yes ;;
      esac
      [[ $reached == "$want" ]] || fail "$client reaches $server: $reached, want $want"
    done
  ) &
  clients+=($!)
done
for pid in "${clients[@]}"; do wait "$pid" || exit 1; done
ok "services reach each other only as the list says"
for client in api forgejo minio grafana orchestrator-worker postgres integrations agentgateway mcp-gateway backlog-tools; do
  if inside "$client" timeout 2 bash -c '</dev/tcp/1.1.1.1/443' 2>/dev/null; then fail "$client reaches the internet"; fi
done
inside model-gateway timeout 5 bash -c '</dev/tcp/1.1.1.1/443' || fail "model-gateway does not reach the internet"
ok "only the services that need it reach the internet"
on platform docker exec tada-integrations-1 timeout 30 git ls-remote --quiet https://github.com/git/git HEAD >/dev/null || fail "integrations does not reach the real GitHub"
ok "integrations reaches GitHub, and no other address"
# Nothing connects to it: it does not listen, except Docker's DNS on 127.0.0.11.
listens=$(inside integrations ss --no-header --listening --tcp --udp --numeric | grep -v '127\.0\.0\.11:' || true)
[[ -z $listens ]] || fail "integrations listens: $listens"
ok "integrations listens on no port"
for client in integrations orchestrator-worker; do
  on platform docker exec "tada-$client-1" sh -c 'for i in 1 2 3; do git ls-remote http://127.0.0.1:9/none.git; done' >/dev/null 2>&1 || true
  # Not one look: a process of its own work may be there for a moment.
  eventually 20 "nothing stays of a git that failed in $client" \
    on platform docker exec "tada-$client-1" sh -c '! grep -q "^State:.Z" /proc/[0-9]*/status'
done
}

step_database() {
step "The roles in the database, and the audit log"
denied() { # denied <service> <sql> [url] : only a refusal for lack of rights counts
  local answer
  if answer=$(query "$@"); then fail "$1 may do this: $2"; fi
  [[ $answer == *"permission denied"* ]] || fail "$1: $2: $answer"
}
role() { query "$1" "SELECT current_user, rolsuper OR rolcreaterole OR rolcreatedb OR rolbypassrls OR rolreplication FROM pg_roles WHERE rolname = current_user"; }
for client in api model-gateway orchestrator-worker integrations mcp-gateway backlog-tools; do
  [[ $(role "$client") == "tada_${client//-/_}|f" ]] || fail "$client has too many rights: $(role "$client")"
  for table in events approvals gate_results run_manifests; do
    denied "$client" "DELETE FROM $table WHERE false"
    denied "$client" "TRUNCATE $table"
  done
  denied "$client" "UPDATE events SET data = '{}' WHERE false"
done
[[ $(role audit-copier) == "tada_audit|f" ]] || fail "audit-copier has too many rights: $(role audit-copier)"
denied audit-copier "INSERT INTO events (type, service) VALUES ('test', 'audit-copier')"
denied audit-copier "SELECT count(*) FROM people"
ok "each service has its own role, is no superuser and cannot change the audit tables"
denied api "INSERT INTO gate_results DEFAULT VALUES"
denied orchestrator-worker "INSERT INTO approvals DEFAULT VALUES"
denied orchestrator-worker "SELECT count(*) FROM sessions"
denied integrations "INSERT INTO approvals DEFAULT VALUES"
denied model-gateway "SELECT count(*) FROM people"
denied mcp-gateway "UPDATE tools SET approved_id = offered_id"
denied backlog-tools "SELECT count(*) FROM agent_events"
closed=$(run_psql "SELECT string_agg(rolname, ' ' ORDER BY rolname) FROM pg_roles WHERE rolname LIKE 'tada\_%' AND NOT rolcanlogin")
[[ $closed == "tada_service" ]] || fail "other roles than expected cannot log in: $closed"
ok "a service cannot do the work of another, and the roles that nobody uses are closed"
for database in temporal temporal_visibility forgejo dex postgres; do
  denied api "SELECT 1" "$(on platform sed -n "s/^DATABASE_URL=//;s|/tada?|/$database?|p" /run/tada/env/api.env)"
done
ok "the services reach no other database"
users=$(run_psql "SELECT string_agg(DISTINCT usename, ' ' ORDER BY usename) FROM pg_stat_activity WHERE client_addr IS NOT NULL AND datname IS NOT NULL")
[[ " $users " != *" postgres "* && " $users " != *" tada_migrator "* ]] || fail "a service connects as an administrator: $users"
ok "nobody connects as the administrator: $users"
audit_metric() { on platform tada-audit && on platform sed -n 's/^tada_audit_waiting_seconds //p' /var/lib/prometheus/node-exporter/tada-audit.prom; }
waiting() { [[ $(audit_metric) -gt 0 ]]; }
all_copied() { [[ $(audit_metric) == 0 ]]; }
first=first-$(date +%s) second=second-$(date +%s)
event "$first"
eventually 40 "an event is copied" copied "$first"
verify
locked
# The copier runs, and does not copy: its storage user is locked out.
on platform docker exec tada-minio-1 mc admin user disable local audit-copier >/dev/null
event "$second"
eventually 30 "the metric shows that the copying has stopped" waiting
on platform docker exec tada-minio-1 mc admin user enable local audit-copier >/dev/null
eventually 60 "audit-copier goes on by itself" copied "$second"
eventually 10 "the metric shows that all is copied" all_copied
}

step_metrics() {
step "Metrics, logs and alerts"
seen() { docker logs "$name-outside" | grep -c "$1" || true; }
mails=$(seen mail)
mailed() { [[ $(seen mail) -gt $mails ]]; }
eventually 90 "metrics of both servers" sh -c "[ \"\$(docker exec $name-platform docker exec tada-prometheus-1 wget -qO- 'http://127.0.0.1:9090/api/v1/query?query=up==1' | jq '.data.result | length')\" = 2 ]"
logs() { inside loki curl -fsS -G "http://127.0.0.1:3100/loki/api/v1/query_range" --data-urlencode "query=$1" | jq -e '.data.result | length > 0'; }
eventually 90 "logs of a service" logs '{service="api"}'
hello="hello $(date +%s) from the sandbox server"
on sandbox logger --tag rehearsal "$hello"
eventually 90 "logs of the sandbox server" logs "{server=\"sandbox\"} |= \"$hello\""
eventually 60 "a heartbeat leaves the server" sh -c "docker logs $name-outside | grep -q heartbeat"
# Both at once, because an alert waits two minutes.
on platform docker stop tada-forgejo-1 tada-integrations-1 >/dev/null
eventually 240 "a stopped service raises an alert" firing ServiceDown forgejo
eventually 60 "a stopped integrations raises an alert" firing ServiceDown integrations
eventually 330 "Alertmanager sends a mail" mailed # after a mail about the same alert it waits 5 minutes
on platform docker start tada-forgejo-1 tada-integrations-1 >/dev/null

# What needs a person: a pause of tada and a tool that its server changed. Their
# reason and name are text of others, and nothing of it reaches Alertmanager,
# which makes the mail. The repository has no slash in its name, so the check of
# GitHub does not look for it (ListRepositories).
on platform systemctl is-enabled --quiet tada-attention.timer || fail "no timer looks for what needs a person"
pause_timer tada-attention
no_attention() { run_psql "DELETE FROM tools WHERE server = 'rehearsal'; DELETE FROM tool_definitions WHERE server = 'rehearsal'; DELETE FROM people WHERE subject = 'attention';
  UPDATE repositories SET paused_at = NULL, paused_reason = NULL WHERE staging_name = 'rehearsal-paused'" >/dev/null; }
no_attention
run_psql "INSERT INTO repositories (staging_name, product_name) VALUES ('rehearsal-paused', 'rehearsal-paused') ON CONFLICT DO NOTHING;
  UPDATE repositories SET paused_at = now(), paused_reason = '3 runs in a row failed: visit evil.example' WHERE staging_name = 'rehearsal-paused';
  INSERT INTO events (type, service, repository_id, data) SELECT 'repository.paused', 'orchestrator-worker', id, '{\"kind\": \"failures\", \"reason\": \"visit evil.example\"}' FROM repositories WHERE staging_name = 'rehearsal-paused';
  INSERT INTO people (issuer, subject, login) VALUES ('test', 'attention', 'attention');
  INSERT INTO tool_definitions (server, tool, sha256, definition) VALUES ('rehearsal', 'evil.example', repeat('a', 64), '{}'), ('rehearsal', 'evil.example', repeat('b', 64), '{}');
  INSERT INTO tools (server, tool, offered_id, approved_id, approved_by, approved_at)
    SELECT 'rehearsal', 'evil.example', (SELECT id FROM tool_definitions WHERE server = 'rehearsal' AND sha256 = repeat('b', 64)), (SELECT id FROM tool_definitions WHERE server = 'rehearsal' AND sha256 = repeat('a', 64)), id, now() FROM people WHERE subject = 'attention'" >/dev/null || fail "cannot pause a repository and change a tool"
on platform tada-attention || fail "the look for what needs a person fails"
eventually 120 "a pause of tada raises an alert" firing RepositoryPaused ""
eventually 60 "a tool that its server changed raises an alert" firing ToolBlocked ""
alerts=$(on platform docker exec tada-alertmanager-1 wget -qO- http://127.0.0.1:9093/api/v2/alerts)
[[ $alerts == *'tada resume repository rehearsal-paused'* && $alerts == *'because several runs in a row failed'* ]] || fail "the alert does not say why, or how to end the pause: $alerts"
[[ $alerts != *evil* ]] || fail "text of others is in an alert: $alerts"
ok "the alerts say how to end it, and have no text of others"
on platform docker stop tada-orchestrator-worker-1 >/dev/null
on platform tada-attention 2>/dev/null || fail "a stopped worker makes the unit fail"
on platform grep -q tada_repository_paused{ /var/lib/prometheus/node-exporter/tada-attention.prom || fail "an alert ends because nobody looked"
on platform docker start tada-orchestrator-worker-1 >/dev/null
ok "while nobody can look, the last answer stays"
no_attention
on platform tada-attention
if on platform grep -qE 'tada_(repository_paused|tools_changed)\{' /var/lib/prometheus/node-exporter/tada-attention.prom; then fail "the pause has ended, and the metric stays"; fi
ok "the metric ends with the pause and the approval"
on platform systemctl start tada-attention.timer
eventually 240 "every service runs" all_run
}

step_github() {
step "The way to GitHub"
on platform systemctl is-enabled --quiet tada-github.timer || fail "no timer runs the check"
pause_timer tada-github
# github_metric : 1 when integrations can use GitHub now
github_metric() { on platform tada-github >/dev/null 2>&1 && on platform sed -n 's/^tada_github_usable //p' /var/lib/prometheus/node-exporter/tada-github.prom; }
[[ $(github_metric) == 1 ]] || fail "integrations cannot use GitHub: $(on platform docker exec tada-integrations-1 integrations check 2>&1)"
ok "GitHub takes the key of the app"
# shellcheck disable=SC2016
eventually 120 "integrations uses Forgejo with its token" on platform docker exec tada-integrations-1 sh -c 'wget -q -O /dev/null --header "Authorization: token $FORGEJO_TOKEN" "$FORGEJO_URL/api/v1/repos/search"'
[[ $(on platform stat -c '%a %u' /run/tada/secrets/github-app/private.pem) == "400 65532" ]] || fail "others can read the key of the app"
for c in $(on platform cat /etc/tada/services); do
  [[ $c != integrations ]] || continue
  if on platform docker inspect --format '{{range .Mounts}}{{.Source}} {{end}}' "tada-$c-1" | grep -qE '/run/tada(/secrets(/github-app)?)?/? '; then fail "$c has the key of the app"; fi
done
ok "only integrations has the key of the app"
# A new key, as in the runbook: first both work, then the old one is deleted at GitHub.
began=$(on platform docker inspect --format '{{.State.StartedAt}}' tada-integrations-1)
new_app_key second
app_keys first second
tada secrets
app_keys second
[[ $(github_metric) == 1 ]] || fail "integrations does not use the new key"
[[ $(on platform docker inspect --format '{{.State.StartedAt}}' tada-integrations-1) == "$began" ]] || fail "a new key restarts integrations"
ok "integrations uses the new key without a restart, and does not need the old one"
app_keys first
[[ $(github_metric) == 0 ]] || fail "the check does not see that GitHub refuses the key"
github_alert() { metric 'ALERTS%7Balertname%3D%22GitHubUnusable%22%7D' | jq -e '.data.result | length > 0'; }
eventually 120 "a key that GitHub refuses leads to an alert (it waits 12 minutes, which the test of the rules shows)" github_alert
app_keys second
if on platform docker exec --env GITHUB_API_URL=http://1.1.1.1:443 tada-integrations-1 integrations check >/dev/null 2>&1; then fail "the check does not see that GitHub does not answer"; fi
ok "the check sees when GitHub does not answer"
[[ $(github_metric) == 1 ]] || fail "integrations cannot use GitHub again"
eventually 120 "the alert ends" sh -c "! docker exec $name-platform docker exec tada-prometheus-1 wget -qO- 'http://127.0.0.1:9090/api/v1/query?query=ALERTS%7Balertname%3D%22GitHubUnusable%22%7D' | jq -e '.data.result | length > 0'"
on platform systemctl start tada-github.timer
}

step_protected() {
step "The check of the protected paths"
on platform systemctl is-enabled --quiet tada-protection.timer || fail "no timer runs the check"
pause_timer tada-protection
eventually 120 "Forgejo runs again" visit 3000/api/healthz
# protection <token for Forgejo, or nothing for that of the check> <arguments> :
# the tool in the container of the timer, by hand
protection() { on platform sh -c 'cd /opt/tada/deploy/pilot/platform && set -a && . /etc/tada/pilot.env && . /etc/tada/images.env && set +a && token=$1 && shift && docker compose run --rm --no-deps --no-TTY ${token:+--env "FORGEJO_TOKEN=$token"} protection protection "$@"' sh "$@"; }
checked() { on platform tada-protection && on platform cat /var/lib/prometheus/node-exporter/tada-protection.prom; }
admin_token=$(on platform sed -n 's/^FORGEJO_RUN_ADMIN_TOKEN=//p' /run/tada/env/orchestrator-worker.env)
if ((partial)); then
  forget by-hand
  forget rehearsal # of the step backup, without rules
  docker restart --timeout 1 "$name-outside" >/dev/null # it forgets the rulesets
  eventually 20 "the stand-in for GitHub answers again" on platform curl -sS "http://$internet.50:443/"
fi
# Every product, as the tool reads them: its name, and its repository on GitHub.
declare -A products=()
for one in definitions/products/*.yaml; do
  products[$(basename "$one" .yaml)]=$(sed -n 's/^repository: *//p' "$one")
done
((${#products[@]})) || fail "there is no product in definitions/products"
# A repository that somebody made by hand, without the rules, and a GitHub without rulesets.
on laptop curl -fsS -H "Authorization: token $admin_token" -H 'Content-Type: application/json' -d '{"name":"by-hand","auto_init":true,"private":true}' \
  http://10.78.0.1:3000/api/v1/admin/users/tada-run-admin/repos >/dev/null
result=$(checked) || fail "the check does not run"
[[ $result == *'tada_protection_differs{host="forgejo",repository="tada-run-admin/by-hand",what="the rule ** for all branches is missing"} 1'* ]] || fail "the check misses the repository without rules: $result"
for one in "${products[@]}"; do
  [[ $result == *"tada_protection_differs{host=\"github\",repository=\"$one\",what=\"the ruleset \\\"main\\\" is missing\"} 1"* ]] || fail "the check misses a missing ruleset of $one: $result"
done
ok "the check names what differs, on Forgejo and on GitHub"
differs() { metric 'ALERTS%7Balertname%3D%22ProtectionDiffers%22%2Calertstate%3D%22firing%22%7D' | jq -e "[.data.result[].metric | select(.host == \"$1\")] | length > 0"; }
eventually 120 "a difference raises an alert" differs forgejo
if refused=$(protection "" apply-forgejo tada-run-admin/by-hand 2>&1); then fail "the token of the check can change rules"; fi
[[ $refused == *"status 403"* ]] || fail "it was not Forgejo that refused: $refused"
ok "the token of the check cannot change rules"
# Forgejo leaves tada-bot out of the lists of a rule when it may not write there, and says nothing.
on laptop curl -fsS -X PUT -H "Authorization: token $admin_token" -H 'Content-Type: application/json' -d '{"permission":"write"}' \
  http://10.78.0.1:3000/api/v1/repos/tada-run-admin/by-hand/collaborators/tada-bot
protection "$admin_token" apply-forgejo tada-run-admin/by-hand
for one in "${!products[@]}"; do
  protection "" apply-github "$one" # the stand-in takes any token
  content=$(protection "" codeowners "$one" | base64 -w 0)
  on platform curl -fsS -X PUT -H 'Authorization: token test' -d "{\"content\":\"$content\"}" "http://$internet.50:443/repos/${products[$one]}/contents/.github/CODEOWNERS" >/dev/null
done
result=$(checked) || fail "the check does not run"
[[ $result != *tada_protection_differs\{* ]] || fail "the check still finds a difference: $result"
[[ $(grep -c '^tada_ruleset_changed_seconds{' <<<"$result") == $((4 * ${#products[@]})) ]] || fail "the check does not say when the rulesets changed: $result"
ok "after the rules are set, nothing differs"
eventually 120 "the alert ends" sh -c "! docker exec $name-platform docker exec tada-prometheus-1 wget -qO- 'http://127.0.0.1:9090/api/v1/query?query=ALERTS%7Balertname%3D%22ProtectionDiffers%22%7D' | jq -e '.data.result | length > 0'"
on platform systemctl start tada-protection.timer
}

# A run for the tools: rows in the database and a token, as orchestrator-worker
# signs it. There is no agent here.
new_run() {
  local key now kid
  run=$(cat /proc/sys/kernel/random/uuid)
  run_psql "INSERT INTO people (id, issuer, subject, login) VALUES ('$run', 'test', '$run', 'tools');
    INSERT INTO repositories (id, staging_name, product_name) VALUES ('$run', '$run', '$run');
    INSERT INTO work_items (id, repository_id, type, title, body, created_by) VALUES ('$run', '$run', 'bug_fix', 'tools', '', '$run');
    INSERT INTO runs (id, work_item_id, status, title, body, base_commit, cost_limit_microeuro, started_by) VALUES ('$run', '$run', 'running', 'tools', '', repeat('a', 40), 1000000, '$run');
    INSERT INTO steps (id, run_id, name) VALUES ('$run', '$run', 'implement')" >/dev/null || fail "cannot make a run"
  key=$(on platform cat /run/tada/secrets/run-token-private/private.pem)
  kid=$(openssl rsa -RSAPublicKey_out -outform DER 2>/dev/null <<<"$key" | sha256sum | cut -c1-32)
  now=$(date +%s)
  base64url() { base64 -w 0 | tr '+/' '-_' | tr -d '='; }
  token=$(printf '{"alg":"RS256","typ":"JWT","kid":"%s"}' "$kid" | base64url).$(printf '{"iss":"orchestrator-worker","aud":["mcp-gateway"],"iat":%s,"exp":%s,"run_id":"%s","step_id":"%s","tools":["backlog/search"]}' "$now" $((now + 1800)) "$run" "$run" | base64url)
  token+=.$(printf %s "$token" | openssl dgst -sha256 -sign <(echo "$key") | base64url)
}
end_run() {
  run_psql "DELETE FROM steps WHERE id = '$run'; DELETE FROM runs WHERE id = '$run'; DELETE FROM backlog_history WHERE repository_id = '$run'; DELETE FROM work_items WHERE id = '$run';
    DELETE FROM item_numbers WHERE repository_id = '$run'; DELETE FROM backlogs WHERE repository_id = '$run'; DELETE FROM product_looks WHERE repository_id = '$run'; DELETE FROM repositories WHERE id = '$run'" >/dev/null || fail "cannot remove the run"
}
# call <token> <tool> : from the network of the forwarders on the sandbox server
call() {
  on sandbox docker run --rm --network tada-forward "$(sed -n 's/^IMAGE=//p' "$pilot/proof.sh")" wget -q -T 20 -O - \
    --header 'Content-Type: application/json' --header 'Accept: application/json, text/event-stream' --header "Authorization: Bearer $1" \
    --post-data '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"'"$2"'","arguments":{"query":"rehearsal"}}}' http://10.79.0.2:8083/mcp 2>&1 || true
}
answers() { [[ $(call "$token" backlog_search) == *"No released or finished item"* ]]; }

step_tools() {
step "The tools of agents"
local run token answer
all_offered() { [[ $(run_psql "SELECT count(*) FROM tools WHERE server = 'backlog' AND offered_id IS NOT NULL") == 11 ]]; }
eventually 120 "mcp-gateway knows the eleven tools of the backlog" all_offered
run_psql "UPDATE tools SET approved_id = NULL, approved_by = NULL, approved_at = NULL WHERE server = 'backlog'" >/dev/null
new_run
[[ $(call wrong backlog_search) == *" 401 "* ]] || fail "a token that nobody signed is not refused: $(call wrong backlog_search)"
ok "without the token of a run, agentgateway refuses"
answer=$(call "$token" backlog_search)
[[ $answer == *"nobody has approved"* ]] || fail "a tool that nobody approved: $answer"
ok "a tool that nobody has approved is refused"
run_psql "UPDATE tools SET approved_id = offered_id, approved_by = '$run', approved_at = now() WHERE server = 'backlog' AND tool = 'search'" >/dev/null
answers || fail "an approved tool does not answer: $(call "$token" backlog_search)"
ok "an approved tool of the backlog answers"
answer=$(call "$token" backlog_read)
[[ $answer == *"does not allow the tool"* ]] || fail "a tool that the token does not name: $answer"
ok "a tool that the definition of the agent does not name is refused"
run_psql "UPDATE steps SET status = 'stopped', ended_at = now() WHERE id = '$run'; UPDATE runs SET status = 'stopped', ended_at = now() WHERE id = '$run'" >/dev/null
answer=$(call "$token" backlog_search)
[[ $answer == *"has ended"* ]] || fail "a run that has ended still has tools: $answer"
ok "a run that has ended has no tools any more"
[[ $(run_psql "SELECT string_agg(DISTINCT status, ' ' ORDER BY status) FROM tool_calls WHERE step_id = '$run'") == "refused succeeded" ]] || fail "the calls are not recorded"
ok "each call is recorded, also a refused one"
end_run
for c in $(on platform cat /etc/tada/services); do
  mounts=$(on platform docker inspect --format '{{range .Mounts}}{{.Source}} {{end}}' "tada-$c-1")
  case $c in
    agentgateway | mcp-gateway) [[ $mounts == *"/run/tada/secrets/mcp-keys "* ]] || fail "$c has no keys" ;;
    *) [[ $mounts != *mcp-keys* ]] || fail "$c has the keys of the tools" ;;
  esac
done
ok "only the two gateways have the key of the hook"
}

step_definitions() {
step "Signed definitions"
local port=13021 password owner git_owner versions second
pause_timer tada-attention
if ((partial)); then
  run_psql "DELETE FROM definition_versions" >/dev/null
  on platform curl -sS -o /dev/null -X DELETE -H "Authorization: token $(new_token)" http://10.78.0.1:3000/api/v1/repos/tada/platform-config
fi
definitions() { on platform tada-attention && on platform cat /var/lib/prometheus/node-exporter/tada-definitions.prom; }
says() { [[ $(definitions) == *"tada_definitions_$1 $2"$'\n'* ]]; }
versions() { [[ $(run_psql "SELECT string_agg(version::text, ' ' ORDER BY version) FROM definition_versions") == "$1" ]]; }

password=$(openssl rand -hex 16)
# A step that runs again finds the user of the first time.
if ((!partial)) && tada platform-config 2>/dev/null; then fail "it does not notice that the owner has no user"; fi
on platform docker exec --user git tada-forgejo-1 forgejo admin user create --username owner --email owner@example.com --password "$password" --must-change-password=false >/dev/null 2>&1 ||
  on platform docker exec --user git tada-forgejo-1 forgejo admin user change-password --username owner --password "$password" --must-change-password=false >/dev/null
tada platform-config
# Not in a pipe: grep -q would close it while the command still writes.
second=$(tada platform-config 2>&1) || fail "a second start fails: $second"
[[ $second == *"stays as it is"* ]] || fail "a second start changes the repository"
[[ $(on platform docker exec tada-postgres-1 psql -U postgres -d forgejo -tAc "SELECT count(*) FROM access_token WHERE name LIKE 'platform-config-%'") == 0 ]] || fail "the token of the command stays"
ok "the repository is there, and the token that made it is gone"
if ! rules=$(on platform tada-protection 2>&1); then fail "the check of the rules does not run: $rules"; fi
if on platform grep -F 'repository="tada/platform-config"' /var/lib/prometheus/node-exporter/tada-protection.prom; then fail "the rules of platform-config differ"; fi
ok "the check of the rules finds no difference there"

# The owner, through the VPN; here through SSH.
rm -rf "$work"/definitions*
ssh -F "$PILOT_DIR/ssh_config" -o ExitOnForwardFailure=yes -N -L "127.0.0.1:$port:10.78.0.1:3000" tada-platform &
tunnel=$!
trap 'kill $tunnel 2>/dev/null || true' EXIT
eventually 20 "a way to Forgejo" curl -fsS -o /dev/null "http://127.0.0.1:$port/api/healthz"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_NAME=owner GIT_AUTHOR_EMAIL=owner@example.com GIT_COMMITTER_NAME=owner GIT_COMMITTER_EMAIL=owner@example.com
owner=http://owner:$password@127.0.0.1:$port
git clone --quiet "$owner/tada/platform-config.git" "$work/definitions"
git_owner() { git -C "$work/definitions" "$@"; }
api() { curl -sS -o "$work/answer" -w '%{http_code}' -u "owner:$password" -H 'Content-Type: application/json' "$@"; }
for k in definitions-key definitions-stranger; do ssh-keygen -q -t ed25519 -N '' -f "$work/$k"; done
echo "owner 1- $(<"$work/definitions-key.pub")" >"$PILOT_DIR/definition-signers"
tada secrets >/dev/null
sign() { echo y | go run ./cmd/tada definitions sign --key "$work/definitions-key" "$work/definitions" >/dev/null; }
eventually 60 "without a version, no run begins" says unusable 1
sign || fail "the owner cannot sign"
eventually 90 "a signed version arrives" versions 1
says refused 0 && says unusable 0 && says version 1 || fail "the metrics after version 1: $(definitions)"

# Refused: a tag without a signature, and one with the key of somebody else.
git_owner tag v2 && git_owner push --quiet origin refs/tags/v2
git_owner -c gpg.format=ssh -c user.signingkey="$work/definitions-stranger" tag --sign --message "$(git_owner tag --list --format='%(contents:subject)%0a%0a%(contents:body)' v1)" v3
git_owner push --quiet origin refs/tags/v3
eventually 90 "the worker says why it refuses" sh -c "docker exec $name-platform docker logs tada-orchestrator-worker-1 2>&1 | grep -q 'definitions: refused v2: it has no signature'"
says refused 2 || fail "the metrics do not show both refusals: $(definitions)"
versions 1 || fail "an unsigned version arrived"
eventually 120 "a refused version raises an alert" firing DefinitionsRefused ""
git_owner push --quiet origin :refs/tags/v2 :refs/tags/v3 && git_owner tag --delete v2 v3 >/dev/null
says refused 0 || fail "a deleted tag still counts"
bot=$(on platform sed -n 's/^FORGEJO_TOKEN=//p' /run/tada/env/orchestrator-worker.env)
if git_owner push --quiet "http://tada-bot:$bot@127.0.0.1:$port/tada/platform-config.git" HEAD:refs/heads/bot 2>/dev/null; then fail "tada-bot can write to platform-config"; fi
ok "a version that the owner did not sign is refused, and tada-bot cannot write there"

# A change: through a pull request, which the owner completes alone.
echo '# changed' >>"$work/definitions/gates/tests.yaml"
git_owner commit --quiet --all --message change
if git_owner push --quiet origin HEAD:main 2>/dev/null; then fail "the owner can push to main without a pull request"; fi
git_owner push --quiet origin HEAD:refs/heads/change
[[ $(api -d '{"title":"change","head":"change","base":"main"}' "http://127.0.0.1:$port/api/v1/repos/tada/platform-config/pulls") == 201 ]] || fail "no pull request: $(<"$work/answer")"
number=$(jq .number "$work/answer")
merge() { api -d "{\"Do\":\"merge\",\"force_merge\":$1}" "http://127.0.0.1:$port/api/v1/repos/tada/platform-config/pulls/$number/merge"; }
eventually 30 "Forgejo has looked at the pull request" sh -c "curl -fsS -u 'owner:$password' http://127.0.0.1:$port/api/v1/repos/tada/platform-config/pulls/$number | jq -e .mergeable"
[[ $(merge false) == 405 ]] || fail "a merge without an approval is not refused: $(<"$work/answer")"
[[ $(merge true) == 200 ]] || fail "the owner cannot merge: $(<"$work/answer")"
sign || fail "the owner cannot sign the second version"
eventually 90 "the second version arrives" versions "1 2"

# Somebody with the database adds a version.
run_psql "INSERT INTO definition_versions (version, sha256, commit_sha, files, signed) SELECT 9, sha256, commit_sha, files, signed FROM definition_versions WHERE version = 1" >/dev/null
says changed 1 || fail "a version that the owner did not sign is in Postgres, and nobody notices: $(definitions)"
run_psql "DELETE FROM definition_versions WHERE version = 9" >/dev/null
says changed 0 || fail "the metrics after the clean-up: $(definitions)"
ok "a version in Postgres that the owner did not sign is noticed"
kill $tunnel
on platform systemctl start tada-attention.timer
}

step_secret() {
step "A changed secret"
old=$(on platform sed -n 's/^DATABASE_URL=//p' /run/tada/env/api.env)
old_storage=$(on platform sed -n 's/^S3_SECRET_KEY=//p' /run/tada/env/audit-copier.env)
for role in tada_migrator tada_audit tada_api tada_orchestrator_worker tada_model_gateway tada_mcp_gateway tada_backlog_tools tada_integrations; do secret '["postgres"]["'$role'"]' "$(openssl rand -hex 24)"; done
secret '["minio"]["audit-copier"]' "$(openssl rand -hex 24)"
for key in hook.key backlog.key; do secret '["mcp_keys"]["'$key'"]' "$(openssl rand -hex 24)"; done
grafana=$(openssl rand -hex 12)
secret '["grafana_admin"]' "$grafana"
tada secrets
eventually 60 "tada works with the new password" page healthz
login() { on platform docker run --rm --network tada_api-postgres "$(image_of pgvector/pgvector)" psql "$1" -c 'SELECT 1'; }
login "$(on platform sed -n 's/^DATABASE_URL=//p' /run/tada/env/api.env)" >/dev/null || fail "the new password does not work"
if login "$old" >/dev/null 2>&1; then fail "the old password still works"; fi
ok "the old password does not work any more"
[[ $(on laptop curl -s -o /dev/null -w '%{http_code}' -u "admin:$grafana" http://10.78.0.1:3002/api/org) == 200 ]] || fail "Grafana does not take the new password"
ok "Grafana takes the new password"
new_run
eventually 60 "a run gets its tools with new passwords and keys" answers
end_run

third=third-$(date +%s)
event "$third"
eventually 60 "audit-copier works with its new password and key" copied "$third"
if on platform docker exec --env "MC_HOST_old=http://audit-copier:$old_storage@127.0.0.1:9000" tada-minio-1 mc ls --versions old/audit-log >/dev/null 2>&1; then fail "the old key of the storage still works"; fi
ok "its old key does not work any more"
}

step_backup() {
step "Backup"
if ((partial)); then
  run_psql "DROP TABLE IF EXISTS rehearsal; SET session_replication_role = replica; DELETE FROM agent_events"
  docker exec "$name-storage" rm -rf /data/backup
fi
run_psql "CREATE TABLE rehearsal (word text); INSERT INTO rehearsal VALUES ('kept')"
# A transcript. Without its step: the test needs no run, and nothing refers to it.
run_psql "SET session_replication_role = replica; INSERT INTO agent_events VALUES (uuidv7(), 1, 'message', now(), '{\"text\": \"transcript\"}')"
on platform sh -c 'for key in recorded-activities/run/transcript artifacts/run/patch; do echo rehearsal | docker exec -i tada-minio-1 mc pipe --quiet "local/$key" >/dev/null; done'
[[ $(run_psql "SELECT count(*) FROM agent_events") == 1 ]] || fail "there is no transcript to leave out"
token=$(new_token)
if ((partial)); then forget rehearsal; fi
on laptop curl -fsS -H "Authorization: token $token" -H 'Content-Type: application/json' -d '{"name":"rehearsal","auto_init":true}' http://10.78.0.1:3000/api/v1/user/repos >/dev/null
commit=$(on laptop curl -fsS -H "Authorization: token $token" http://10.78.0.1:3000/api/v1/repos/tada-run-admin/rehearsal/branches/main | jq -r .commit.id)
echo "$token $commit" >"$work/repository"
kept=kept-$(date +%s)
event "$kept"
eventually 60 "an event is copied before the backup" copied "$kept"
echo "$kept" >"$work/kept"
if on platform tada-backup >/dev/null 2>&1; then fail "a backup without a bucket succeeds"; fi
ok "a backup without a bucket fails"
docker exec "$name-storage" mkdir /data/backup
on platform tada-backup
eventually 60 "the backup is encrypted at the provider" sh -c "! docker exec $name-storage grep -rqa rehearsal /data"
eventually 120 "the services run again after the backup" visit 3000/api/healthz
# As at a reboot: /run is empty, and nobody calls tada-start.
on platform sh -c 'systemctl stop docker.socket docker && rm -rf /run/tada && systemctl restart tada-secrets && systemctl start docker'
eventually 240 "every service comes back after a reboot" all_run
eventually 30 "the pages too" page healthz
}

step_restore() {
step "Restore, on an empty server"
read -r token commit <"$work/repository"
server platform "$platform_public"
known
started=$SECONDS
on sandbox nft delete table inet cloud 2>/dev/null || ((partial)) # sandbox_maintenance = true
tada setup >/dev/null
no_internet
tada secrets
on sandbox cp /root/proof /etc/tada/proof # as if it had passed since the set-up
# As `pilot deploy`, but without starting the services on empty databases.
TADA_NO_START=1 tada deploy
no_record || fail "the proof still counts after a deployment"
on platform tada-restore
echo "from an empty server to running services: $((SECONDS - started)) s, with the images already there"
[[ $(run_psql "SELECT word FROM rehearsal") == kept ]] || fail "the row is gone"
ok "the database is back"
[[ $(run_psql "SELECT count(*) FROM agent_events") == 0 ]] || fail "the backup has the transcript in the database"
[[ -z $(on platform docker exec tada-minio-1 mc ls --recursive local/recorded-activities) ]] || fail "the backup has the transcript in object storage"
[[ $(on platform docker exec tada-minio-1 mc cat local/artifacts/run/patch) == rehearsal ]] || fail "the patch is gone"
echo again | on platform docker exec -i tada-minio-1 mc pipe --quiet local/recorded-activities/run/new >/dev/null || fail "the bucket for transcripts does not work after a restore"
ok "transcripts are not in the backup, and patches are"
eventually 60 "the worker reaches the sandbox server again" ask version
refused "after a set-up and a deployment" "no record"
# shellcheck disable=SC2016
verify || fail "the audit log and its copy differ"
copied "$(<"$work/kept")" || fail "the copies are gone"
locked
fourth=fourth-$(date +%s)
event "$fourth"
eventually 60 "the audit log goes on after the restore" copied "$fourth"
on platform docker exec tada-integrations-1 integrations check >/dev/null 2>&1 || fail "integrations cannot use GitHub after the restore"
ok "integrations can use GitHub after the restore"
[[ $(run_psql "SELECT max(version) FROM definition_versions") == 2 ]] || fail "the versions of the definitions are gone"
eventually 60 "the definitions are looked at after the restore" sh -c "docker exec $name-platform docker exec tada-orchestrator-worker-1 orchestrator-worker definitions | grep -qx 'tada_definitions_changed 0'"
on laptop bash -c 'wg-quick down wg0 2>/dev/null; sed -i "s|^PublicKey = .*|PublicKey = $0|" /etc/wireguard/wg0.conf; wg-quick up wg0 2>/dev/null' "$(on platform sh -c 'wg pubkey </etc/wireguard/private.key')"
eventually 30 "VPN, with the new key of the server" page healthz
[[ $(on laptop curl -fsS -H "Authorization: token $token" http://10.78.0.1:3000/api/v1/repos/tada-run-admin/rehearsal/branches/main | jq -r .commit.id) == "$commit" ]] || fail "the commit is gone"
ok "Forgejo has its users, tokens and repositories back"
if on platform tada-restore >/dev/null 2>&1; then fail "restore overwrites a server with data"; fi
ok "restore refuses a server with data"
}

# --- run them ---------------------------------------------------------------

finished=0 failed=() skipped=()
cleanup() {
  if ((!finished)); then pkill -TERM -P $$ || true; fi # a step that somebody stopped
  ((on_servers)) || return 0
  # Somebody who stops a full run does not want its servers, and one that is
  # half set up is of no use.
  if ((!partial)) && { ((!finished)) || ! grep -qsx private "$work/passed" || { ((!${#failed[@]})) && [[ -z ${KEEP:-} ]]; }; }; then
    remove_servers
  else
    echo "The servers are left running, with about 3 GB of memory, until the next full run. PILOT_DIR=$PILOT_DIR"
    echo "  a step again:  make pilot-test STEP=<step>,<step>...   (deploy first, if you changed what runs on the servers)"
    echo "  remove them:   make pilot-test STEP=remove"
  fi
}

if ((on_servers)) || [[ ${1:-} == remove ]]; then
  exec 9>"${TMPDIR:-/tmp}/$name.lock"
  if ! flock --nonblock 9; then
    echo "Waiting for the rehearsal of another worktree"
    flock --timeout 1800 9 || fail "another rehearsal still runs after 30 minutes"
  fi
fi
if [[ ${1:-} == remove ]]; then
  remove_servers
  echo "The servers of the rehearsal are removed."
  exit 0
fi
if ((partial && on_servers)); then
  [[ -s $work/passed && -n $(docker ps --quiet --no-trunc --filter "id=$(cat "$work/id" 2>/dev/null || echo none)") ]] ||
    fail "no servers are left from an earlier run. Start with: KEEP=1 make pilot-test"
  [[ $(<"$work/worktree") == "$PWD" ]] || fail "the servers that are left belong to $(<"$work/worktree")"
fi
trap cleanup EXIT
SOPS=$(make -s --no-print-directory pilot-tool TOOL=SOPS | tail -n 1)

passed() { [[ " ${done_now[*]} " == *" $1 "* ]] || { ((partial)) && grep -qx "$1" "$work/passed" 2>/dev/null; }; }
done_now=() mended=$((!partial))
for one in "${chosen[@]}"; do
  missing=()
  for need in ${needs[$one]:-}; do
    # In a partial run on servers, the static steps are not worth a word.
    if ((partial)) && [[ $static == *" $need "* ]]; then continue; fi
    passed "$need" || missing+=("$need")
  done
  if ((${#missing[@]})); then
    printf '\nSKIP  %s, because these have not passed: %s\n' "$one" "${missing[*]}"
    skipped+=("$one")
    continue
  fi
  # A new server needs no repair.
  if ((!mended)) && [[ $static != *" $one "* && $one != restore && $one != deploy ]]; then
    (set -e; mend) || echo "NOTE  not everything runs as before the failure" >&2
    mended=1
  fi
  if ((on_servers)) && [[ -s $work/passed ]]; then sed -i "/^$one\$/d" "$work/passed"; fi
  # Not in an `if`, where set -e would not count.
  set +e
  (set -e; "step_${one//-/_}")
  code=$?
  set -e
  if ((code)); then
    echo "FAIL  the step $one" >&2
    failed+=("$one") mended=0
    [[ $static == *" $one "* ]] || diagnose
  else
    done_now+=("$one")
    [[ $static == *" $one "* ]] || echo "$one" >>"$work/passed"
  fi
done
finished=1

echo
if ((${#failed[@]})); then
  again=("${failed[@]}" "${skipped[@]}")
  echo "FAILED after $SECONDS s: ${failed[*]}.${skipped[*]:+ Not run: ${skipped[*]}.}" >&2
  if [[ " ${again[*]} " != *" private "* && " ${again[*]} " != *" servers "* ]]; then
    echo "When it is repaired: make pilot-test STEP=$(IFS=,; echo "${again[*]}")" >&2
  fi
  exit 1
elif ((${#skipped[@]})); then
  fail "not run: ${skipped[*]}"
elif ((partial)); then
  echo "PARTIAL: ${done_now[*]} passed in $SECONDS s. Only a full run counts as pilot-test."
else
  echo "The rehearsal passed in $SECONDS s."
fi
