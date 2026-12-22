#!/usr/bin/env bash
# Rehearse the pilot with two containers that stand in for its servers: set-up,
# deployment, firewalls, VPN, isolation, a changed secret, alerts, the key for
# GitHub, the check of the protected paths, backup, and restore on an empty server. It has networks and names of its own and does not
# touch the local stack. Needs about 4 GB of memory and the internet; the first
# run downloads 3 GB of images, which stay in two volumes for the next one.
#
# What it cannot show: Hetzner's Cloud Firewall, network, metadata address and
# kernel, GitHub, for which outside.py stands in, and mail that arrives.
#
# Usage: deploy/pilot/test/run.sh [quick]   (normally run as: make pilot-test)
#   quick: only what needs no servers. KEEP=1 leaves everything running.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../../.."
pilot=$PWD/deploy/pilot
TERRAFORM_IMAGE=hashicorp/terraform:1.17.3@sha256:6d6999dfef9c3b8c2e2b34bd13cd8c5f856b17565933d505c62add4893891a0f
PYTHON_IMAGE=python:3.13-alpine@sha256:2dafa4c95926379dcc636436837cce19e084c7c42cf65f141e011529febca06e
image_of() { sed -n "s|^ *image: *\($1[^ ]*\).*|\1|p" "$pilot/platform/compose.yaml" | head -n 1; }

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

step "Terraform, without credentials"
docker run --rm --volume "$pilot/terraform:/code:ro" --workdir /code --env TF_DATA_DIR=/tmp/data --entrypoint sh "$TERRAFORM_IMAGE" -c \
  'terraform init -backend=false -input=false -lockfile=readonly >/dev/null && terraform fmt -check -recursive && terraform validate -no-color && terraform test -no-color'

step "The rules for alerts, and the configuration of the telemetry"
docker run --rm --volume "$pilot/platform/config:/config:ro" --workdir /config --entrypoint sh "$(image_of prom/prometheus)" -c \
  'promtool check config --syntax-only prometheus.yaml && promtool check rules alerts.yaml && promtool test rules alerts-test.yaml'
docker run --rm --volume "$pilot/platform/config:/config:ro" --entrypoint amtool "$(image_of prom/alertmanager)" check-config /config/alertmanager.yaml
docker run --rm --volume "$pilot/platform/config:/config:ro" "$(image_of grafana/alloy)" validate /config/alloy.alloy
[[ ${1:-} != quick ]] || exit 0

# Not an error: the ranges change at any time, and GitHubUnusable notices what matters.
listed=$(grep -v '^#' "$pilot/platform/github-addresses.txt")
if now=$(curl -fsS --max-time 20 https://api.github.com/meta | jq -r '.git + .api | unique[] | select(contains(":") | not)'); then
  [[ $now == "$listed" ]] || echo "NOTE  GitHub has other addresses now: make platform/github-addresses.txt again"
fi

# --- two servers ------------------------------------------------------------

name=tada-pilot-test
exec 9>"${TMPDIR:-/tmp}/$name.lock"
if ! flock --nonblock 9; then
  echo "Waiting for the rehearsal of another worktree"
  flock --timeout 1800 9 || fail "another rehearsal still runs after 30 minutes"
fi
work=$(mktemp -d)
export PILOT_DIR=$work/pilot TADA_TEST=1
cleanup() {
  code=$?
  if ((code)) && docker inspect "$name-platform" >/dev/null 2>&1; then
    docker exec "$name-platform" sh -c 'docker ps --all --format "{{.Names}} {{.Status}}"; systemctl --failed --no-legend; journalctl --priority warning --lines 60 --no-pager _TRANSPORT=syslog _TRANSPORT=journal _TRANSPORT=stdout' >&2 || true
  fi
  if [[ -n ${KEEP:-} ]]; then echo "left running; PILOT_DIR=$PILOT_DIR"; return; fi
  docker rm --force --volumes "$name"-{platform,sandbox,outside,storage,laptop} >/dev/null 2>&1 || true
  docker network rm "$name-internet" "$name-private" >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT

# Addresses for examples (RFC 5737) play the internet.
internet=198.51.100
platform_public=$internet.10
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
}
on() {
  local server=$1
  shift
  docker exec -i "$name-$server" "$@"
}
tada() { "$pilot/pilot" "$@"; }

step "Two empty servers"
for role in platform sandbox; do
  docker build --quiet --build-arg "ROLE=$role" --tag "$name-$role" --file "$pilot/test/server.Dockerfile" "$pilot" >/dev/null
done
# What an interrupted rehearsal left.
docker rm --force --volumes "$name"-{platform,sandbox,outside,storage,laptop} >/dev/null 2>&1 || true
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

step "The private directory, with new secrets"
tada init
SOPS=$(make -s --no-print-directory pilot-tool TOOL=SOPS | tail -n 1)
export SOPS_AGE_KEY_FILE=$PILOT_DIR/operator.age.key
grep -qE 'BEGIN PRIVATE|BEGIN CERT|set-me' "$PILOT_DIR"/{secrets,operator}.sops.yaml && fail "a secret is readable in the encrypted file"
ok "the secrets are encrypted"
secret() { "$SOPS" set "$PILOT_DIR/secrets.sops.yaml" "$1" "\"$2\""; }
secret '["alerts"]["smtp_password"]' test
secret '["alerts"]["heartbeat_url"]' "http://$internet.50:443/"
secret '["backup"]["s3_access_key"]' backup
secret '["backup"]["s3_secret_key"]' backup-test
secret '["protection"]["github_token"]' test
# new_app_key <name> : a key as GitHub gives it out, brought into the file as the runbook says
new_app_key() {
  openssl genrsa -traditional -out "$work/$1.pem" 2048 2>/dev/null
  jq -Rs . "$work/$1.pem" | "$SOPS" set --value-stdin "$PILOT_DIR/secrets.sops.yaml" '["github_app"]["private.pem"]'
}
# app_keys <name>... : the keys that GitHub takes from now on
app_keys() { for k in "$@"; do openssl rsa -in "$work/$k.pem" -noout -modulus; done | docker exec -i "$name-outside" sh -c 'cat >/keys'; }
new_app_key first
app_keys first
wg_image=$name-platform # has wg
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
EOF
printf '  IdentityFile %s\n  IdentitiesOnly yes\n' "$work/key" >"$PILOT_DIR/ssh_config.local"
# The test knows the keys of the servers. A person compares them.
known() { for s in platform sandbox; do echo "tada-$s $(on "$s" cat /etc/ssh/ssh_host_ed25519_key.pub)"; done >"$PILOT_DIR/known_hosts"; }
known

step "Set-up, and deployment"
tada setup
tada secrets
tada deploy
ok "all services run"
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
no_internet

step "The users and tokens of tada in Forgejo"
tada forgejo-tokens
eventually 60 "orchestrator-worker reaches the sandbox server over SSH, and has gVisor" \
  sh -c "docker exec $name-platform docker logs tada-orchestrator-worker-1 2>&1 | grep -q 'sandboxes with the runtime runsc'"
on platform docker exec tada-orchestrator-worker-1 git --version >/dev/null || fail "the worker has no git"
# The key of the worker opens the socket of docker-proxy and nothing else.
answer=$(on platform ssh -T -i /etc/tada/ssh/worker -o UserKnownHostsFile=/etc/tada/ssh/known_hosts tada-worker@10.77.0.3 id </dev/null 2>&1 || true)
[[ $answer != *uid=* ]] || fail "the key of the worker runs other commands"
ok "the key of the worker runs no other command"
if on platform docker exec tada-orchestrator-worker-1 docker --host ssh://tada-worker@10.77.0.3 run --rm -v /:/host alpine true >/dev/null 2>&1; then
  fail "the worker may mount the disk of the sandbox server"
fi
ok "docker-proxy refuses a container with the disk of the host"

# ask <arguments of docker> : what orchestrator-worker would get from docker-proxy
ask() { on platform docker exec tada-orchestrator-worker-1 docker --host ssh://tada-worker@10.77.0.3 "$@" 2>&1; }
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

step "The proof of ADR-0005"
refused "before the proof" "no record"
tada proof
permitted "after the proof"

step "The proof counts only for the server as it was"
on sandbox sh -c 'cp /etc/tada/firewall.nft /root/firewall.nft && echo "# another rule" >>/etc/tada/firewall.nft'
refused "after a change of the firewall" "firewall.nft has changed"
on sandbox sh -c 'cat /root/firewall.nft >/etc/tada/firewall.nft'
on sandbox cp /etc/tada/proof /root/proof
on sandbox systemctl restart docker
eventually 60 "docker-proxy runs again after a restart of Docker" ready
permitted "after a restart, with the same proof"
on sandbox nft delete table inet cloud # sandbox_maintenance = true
no_record() { on sandbox test ! -e /etc/tada/proof; }
eventually 60 "a way to the internet ends the proof" no_record
no_internet
refused "after the server was open" "no record"

step "From the internet, and over the VPN"
key=$(on platform sh -c 'wg pubkey </etc/wireguard/private.key')
docker run --detach --privileged --name "$name-laptop" --network "$name-internet" --ip "$internet.70" --entrypoint sleep "$wg_image" infinity >/dev/null
scan() { on laptop nmap -n -Pn -sT -p- --min-rate 2000 --max-retries 2 --open -oG - "$1" | grep -oE '[0-9]+/open/tcp' | tr '\n' ' '; }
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
visit() { on laptop curl -fsS --max-time 5 -o /dev/null "http://10.78.0.1:$1"; }
eventually 20 "VPN: tada" visit 8080/healthz
eventually 5 "VPN: Dex" visit 5556/dex/.well-known/openid-configuration
eventually 5 "VPN: Forgejo" visit 3000/api/healthz
eventually 5 "VPN: Grafana" visit 3002/api/health
eventually 5 "VPN: Temporal's UI" visit 8233/healthz
location=$(on laptop curl -sS -o /dev/null -w '%{redirect_url}' 'http://10.78.0.1:5556/dex/auth/github?client_id=tada&response_type=code&scope=openid&redirect_uri=/dex/device/callback')
[[ $location == *github.com/login/oauth* || $location == *state=* ]] || fail "Dex does not lead to GitHub: $location"
ok "the login leads to GitHub"
on laptop ssh-keyscan -T 5 10.78.0.1 2>/dev/null | grep -q ed25519 || fail "no SSH over the VPN"
ok "VPN: SSH"
if on laptop timeout 3 bash -c '</dev/tcp/10.77.0.3/22' 2>/dev/null; then fail "the VPN leads to the sandbox server"; fi
ok "the VPN does not lead to the sandbox server"

step "Between the services"
inside() { # inside <container> <command> : in the network of a container
  local pid
  pid=$(on platform docker inspect --format '{{.State.Pid}}' "tada-$1-1")
  shift
  on platform nsenter --net="/proc/$pid/ns/net" "$@"
}
address() { on platform docker inspect --format '{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}' "tada-$1-1"; }
# Every service tries every address of every other one; only the list may open.
clients=()
for client in api model-gateway forgejo minio package-mirror dex grafana temporal-ui audit-copier integrations; do
  ( # each client by itself: a closed port takes a second
    for target in postgres:5432 temporal:7233 minio:9000 forgejo:3000 dex:5556 prometheus:9090 loki:3100 alertmanager:9093; do
      server=${target%:*} port=${target#*:} reached=no
      [[ $client != "$server" ]] || continue
      for ip in $(address "$server"); do
        if inside "$client" timeout 1 bash -c "</dev/tcp/$ip/$port" 2>/dev/null; then reached=yes; fi
      done
      want=no
      case "$client $server" in
        "api postgres" | "api temporal" | "api dex" | "api minio" | "model-gateway postgres" | "forgejo postgres" | "dex postgres" | "grafana prometheus" | "grafana loki" | "temporal-ui temporal" | "audit-copier postgres" | "audit-copier minio" | "integrations postgres" | "integrations forgejo") want=yes ;;
      esac
      [[ $reached == "$want" ]] || fail "$client reaches $server: $reached, want $want"
    done
  ) &
  clients+=($!)
done
for pid in "${clients[@]}"; do wait "$pid" || exit 1; done
ok "services reach each other only as the list says"
for client in api forgejo minio grafana orchestrator-worker postgres integrations; do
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

step "The roles in the database, and the audit log"
# query <service> <sql> : with the login that this service has
query() {
  local url network=$1-postgres
  url=$(on platform sed -n 's/^DATABASE_URL=//p' "/run/tada/env/$1.env")
  case $1 in model-gateway) network=gateway-postgres ;; integrations) network=integrations-postgres ;; orchestrator-worker) network=worker-postgres ;; audit-copier) network=audit-postgres ;; esac
  on platform docker run --rm --network "tada_$network" "$(image_of pgvector/pgvector)" psql "${3:-$url}" --no-psqlrc --set ON_ERROR_STOP=1 -qtAc "$2" 2>&1
}
denied() { # denied <service> <sql> [url] : only a refusal for lack of rights counts
  local answer
  if answer=$(query "$@"); then fail "$1 may do this: $2"; fi
  [[ $answer == *"permission denied"* ]] || fail "$1: $2: $answer"
}
role() { query "$1" "SELECT current_user, rolsuper OR rolcreaterole OR rolcreatedb OR rolbypassrls OR rolreplication FROM pg_roles WHERE rolname = current_user"; }
for client in api model-gateway orchestrator-worker integrations; do
  [[ $(role "$client") == "tada_service|f" ]] || fail "$client has too many rights: $(role "$client")"
  for table in events approvals gate_results run_manifests; do
    denied "$client" "DELETE FROM $table WHERE false"
    denied "$client" "TRUNCATE $table"
  done
  denied "$client" "UPDATE events SET data = '{}' WHERE false"
done
[[ $(role audit-copier) == "tada_audit|f" ]] || fail "audit-copier has too many rights: $(role audit-copier)"
denied audit-copier "INSERT INTO events (type, service) VALUES ('test', 'audit-copier')"
denied audit-copier "SELECT count(*) FROM people"
ok "no service is a superuser or can change the audit tables"
for database in temporal temporal_visibility forgejo dex postgres; do
  denied api "SELECT 1" "$(on platform sed -n "s/^DATABASE_URL=//;s|/tada?|/$database?|p" /run/tada/env/api.env)"
done
ok "the services reach no other database"
run_psql() { on platform docker exec -i tada-postgres-1 psql -U postgres -d tada -qtAc "$1"; }
users=$(run_psql "SELECT string_agg(DISTINCT usename, ' ' ORDER BY usename) FROM pg_stat_activity WHERE client_addr IS NOT NULL AND datname IS NOT NULL")
[[ " $users " != *" postgres "* && " $users " != *" tada_migrator "* ]] || fail "a service connects as an administrator: $users"
ok "nobody connects as the administrator: $users"
event() { query api "INSERT INTO events (type, service, data) VALUES ('test.event', 'api', '{\"mark\": \"$1\"}')" >/dev/null || fail "api cannot add an event"; }
# copied <mark> : the mark is in a copy
copied() { on platform sh -c 'docker exec tada-minio-1 mc ls --recursive --json local/audit-log | jq -r "\"local/audit-log/\" + .key" | xargs docker exec tada-minio-1 mc cat' | grep "$1" >/dev/null; }
verify() { on platform docker exec tada-audit-copier-1 audit-copier verify; }
audit_metric() { on platform tada-audit && on platform sed -n 's/^tada_audit_waiting_seconds //p' /var/lib/prometheus/node-exporter/tada-audit.prom; }
waiting() { [[ $(audit_metric) -gt 0 ]]; }
all_copied() { [[ $(audit_metric) == 0 ]]; }
event first
eventually 40 "an event is copied" copied first
verify
locked() { # the administrator of MinIO, without the special request
  local key answer
  key=$(on platform docker exec tada-minio-1 mc ls --recursive --json local/audit-log | jq -r .key | head -n 1)
  answer=$(on platform docker exec tada-minio-1 mc rm --versions --force "local/audit-log/$key" 2>&1) && fail "a copy can be deleted"
  [[ $answer == *"WORM protected"* ]] || fail "deleting a copy: $answer"
  answer=$(on platform docker exec tada-minio-1 mc rm --versions --force --bypass "local/audit-log/$key" 2>&1) && fail "the administrator can delete a copy with a special request"
  [[ $answer == *"WORM protected"* ]] || fail "deleting a copy with a special request: $answer"
  ok "a copy cannot be deleted, not even by the administrator with a special request"
}
locked
# The copier runs, and does not copy: its storage user is locked out.
on platform docker exec tada-minio-1 mc admin user disable local audit-copier >/dev/null
event second
eventually 30 "the metric shows that the copying has stopped" waiting
on platform docker exec tada-minio-1 mc admin user enable local audit-copier >/dev/null
eventually 60 "audit-copier goes on by itself" copied second
eventually 10 "the metric shows that all is copied" all_copied

step "Metrics, logs and alerts"
metric() { on platform docker exec tada-prometheus-1 wget -qO- "http://127.0.0.1:9090/api/v1/query?query=$1"; }
eventually 90 "metrics of both servers" sh -c "[ \"\$(docker exec $name-platform docker exec tada-prometheus-1 wget -qO- 'http://127.0.0.1:9090/api/v1/query?query=up==1' | jq '.data.result | length')\" = 2 ]"
logs() { inside loki curl -fsS -G "http://127.0.0.1:3100/loki/api/v1/query_range" --data-urlencode "query=$1" | jq -e '.data.result | length > 0'; }
eventually 90 "logs of a service" logs '{service="api"}'
on sandbox logger --tag rehearsal "hello from the sandbox server"
eventually 90 "logs of the sandbox server" logs '{server="sandbox"} |= "hello from the sandbox server"'
eventually 60 "a heartbeat leaves the server" sh -c "docker logs $name-outside | grep -q heartbeat"
on platform docker stop tada-forgejo-1 >/dev/null
firing() { on platform docker exec tada-alertmanager-1 wget -qO- http://127.0.0.1:9093/api/v2/alerts | jq -e --arg n "$1" --arg s "$2" 'any(.[]; .labels.alertname == $n and (.labels.service // "") == $s)'; }
eventually 240 "a stopped service raises an alert" firing ServiceDown forgejo
eventually 90 "Alertmanager sends a mail" sh -c "docker logs $name-outside | grep -q mail"
on platform docker start tada-forgejo-1 >/dev/null

step "The way to GitHub"
on platform systemctl is-enabled --quiet tada-github.timer || fail "no timer runs the check"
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
on platform docker stop tada-integrations-1 >/dev/null
eventually 240 "a stopped integrations raises an alert" firing ServiceDown integrations
on platform docker start tada-integrations-1 >/dev/null

step "The check of the protected paths"
on platform systemctl is-enabled --quiet tada-protection.timer || fail "no timer runs the check"
eventually 120 "Forgejo runs again" visit 3000/api/healthz
# protection <token for Forgejo, or nothing for that of the check> <arguments> :
# the tool in the container of the timer, by hand
protection() { on platform sh -c 'cd /opt/tada/deploy/pilot/platform && set -a && . /etc/tada/pilot.env && . /etc/tada/images.env && set +a && token=$1 && shift && docker compose run --rm --no-deps --no-TTY ${token:+--env "FORGEJO_TOKEN=$token"} protection protection "$@"' sh "$@"; }
checked() { on platform tada-protection && on platform cat /var/lib/prometheus/node-exporter/tada-protection.prom; }
admin_token=$(on platform sed -n 's/^FORGEJO_RUN_ADMIN_TOKEN=//p' /run/tada/env/orchestrator-worker.env)
# A repository that somebody made by hand, without the rules, and a GitHub without rulesets.
on laptop curl -fsS -H "Authorization: token $admin_token" -H 'Content-Type: application/json' -d '{"name":"by-hand","auto_init":true,"private":true}' \
  http://10.78.0.1:3000/api/v1/admin/users/tada-run-admin/repos >/dev/null
result=$(checked) || fail "the check does not run"
[[ $result == *'tada_protection_differs{host="forgejo",repository="tada-run-admin/by-hand",what="the rule ** for all branches is missing"} 1'* ]] || fail "the check misses the repository without rules: $result"
[[ $result == *'tada_protection_differs{host="github",repository="mstarch-dk/market-radar",what="the ruleset \"main\" is missing"} 1'* ]] || fail "the check misses a missing ruleset: $result"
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
protection "" apply-github market-radar # the stand-in takes any token
content=$(protection "" codeowners market-radar | base64 -w 0)
on platform curl -fsS -X PUT -H 'Authorization: token test' -d "{\"content\":\"$content\"}" "http://$internet.50:443/repos/mstarch-dk/market-radar/contents/.github/CODEOWNERS" >/dev/null
result=$(checked) || fail "the check does not run"
[[ $result != *tada_protection_differs\{* ]] || fail "the check still finds a difference: $result"
[[ $(grep -c '^tada_ruleset_changed_seconds{' <<<"$result") == 3 ]] || fail "the check does not say when the rulesets changed: $result"
ok "after the rules are set, nothing differs"
eventually 120 "the alert ends" sh -c "! docker exec $name-platform docker exec tada-prometheus-1 wget -qO- 'http://127.0.0.1:9090/api/v1/query?query=ALERTS%7Balertname%3D%22ProtectionDiffers%22%7D' | jq -e '.data.result | length > 0'"

step "A changed secret"
old=$(on platform sed -n 's/^DATABASE_URL=//p' /run/tada/env/api.env)
old_storage=$(on platform sed -n 's/^S3_SECRET_KEY=//p' /run/tada/env/audit-copier.env)
for role in tada_service tada_migrator tada_audit; do secret '["postgres"]["'$role'"]' "$(openssl rand -hex 24)"; done
secret '["minio"]["audit-copier"]' "$(openssl rand -hex 24)"
secret '["grafana_admin"]' test-grafana
tada secrets
eventually 60 "tada works with the new password" visit 8080/healthz
login() { on platform docker run --rm --network tada_api-postgres "$(image_of pgvector/pgvector)" psql "$1" -c 'SELECT 1'; }
login "$(on platform sed -n 's/^DATABASE_URL=//p' /run/tada/env/api.env)" >/dev/null || fail "the new password does not work"
if login "$old" >/dev/null 2>&1; then fail "the old password still works"; fi
ok "the old password does not work any more"
[[ $(on laptop curl -s -o /dev/null -w '%{http_code}' -u admin:test-grafana http://10.78.0.1:3002/api/org) == 200 ]] || fail "Grafana does not take the new password"
ok "Grafana takes the new password"

event third
eventually 60 "audit-copier works with its new password and key" copied third
if on platform docker exec --env "MC_HOST_old=http://audit-copier:$old_storage@127.0.0.1:9000" tada-minio-1 mc ls --versions old/audit-log >/dev/null 2>&1; then fail "the old key of the storage still works"; fi
ok "its old key does not work any more"

step "Backup"
run_psql "CREATE TABLE rehearsal (word text); INSERT INTO rehearsal VALUES ('kept')"
# A transcript. Without its step: the test needs no run, and nothing refers to it.
run_psql "SET session_replication_role = replica; INSERT INTO agent_events VALUES (uuidv7(), 1, 'message', now(), '{\"text\": \"transcript\"}')"
on platform sh -c 'for key in recorded-activities/run/transcript artifacts/run/patch; do echo rehearsal | docker exec -i tada-minio-1 mc pipe --quiet "local/$key" >/dev/null; done'
[[ $(run_psql "SELECT count(*) FROM agent_events") == 1 ]] || fail "there is no transcript to leave out"
token=$(on platform docker exec --user git tada-forgejo-1 forgejo admin user generate-access-token --username tada-run-admin --token-name rehearsal --scopes write:user,write:repository --raw)
on laptop curl -fsS -H "Authorization: token $token" -H 'Content-Type: application/json' -d '{"name":"rehearsal","auto_init":true}' http://10.78.0.1:3000/api/v1/user/repos >/dev/null
commit=$(on laptop curl -fsS -H "Authorization: token $token" http://10.78.0.1:3000/api/v1/repos/tada-run-admin/rehearsal/branches/main | jq -r .commit.id)
if on platform tada-backup >/dev/null 2>&1; then fail "a backup without a bucket succeeds"; fi
ok "a backup without a bucket fails"
docker exec "$name-storage" mkdir /data/backup
on platform tada-backup
eventually 60 "the backup is encrypted at the provider" sh -c "! docker exec $name-storage grep -rqa rehearsal /data"
eventually 120 "the services run again after the backup" visit 3000/api/healthz
# As at a reboot: /run is empty, and nobody calls tada-start.
on platform sh -c 'systemctl stop docker.socket docker && rm -rf /run/tada && systemctl restart tada-secrets && systemctl start docker'
all_run() {
  on platform sh -c 'for s in $(cat /etc/tada/services); do
    state=$(docker inspect --format "{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}" "tada-$s-1") || exit 1
    case $state in "running " | "running healthy") ;; *) exit 1 ;; esac
  done'
}
eventually 240 "every service comes back after a reboot" all_run

step "Restore, on an empty server"
server platform "$platform_public"
known
started=$SECONDS
on sandbox nft delete table inet cloud # sandbox_maintenance = true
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
copied third || fail "the copies are gone"
locked
event fourth
eventually 60 "the audit log goes on after the restore" copied fourth
on platform docker exec tada-integrations-1 integrations check >/dev/null 2>&1 || fail "integrations cannot use GitHub after the restore"
ok "integrations can use GitHub after the restore"
on laptop bash -c 'wg-quick down wg0 2>/dev/null; sed -i "s|^PublicKey = .*|PublicKey = $0|" /etc/wireguard/wg0.conf; wg-quick up wg0 2>/dev/null' "$(on platform sh -c 'wg pubkey </etc/wireguard/private.key')"
eventually 30 "VPN, with the new key of the server" visit 8080/healthz
[[ $(on laptop curl -fsS -H "Authorization: token $token" http://10.78.0.1:3000/api/v1/repos/tada-run-admin/rehearsal/branches/main | jq -r .commit.id) == "$commit" ]] || fail "the commit is gone"
ok "Forgejo has its users, tokens and repositories back"
if on platform tada-restore >/dev/null 2>&1; then fail "restore overwrites a server with data"; fi
ok "restore refuses a server with data"

echo
echo "The rehearsal passed in $SECONDS s."
