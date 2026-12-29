#!/usr/bin/env bash
# Decrypt /etc/tada/secrets.sops.yaml into /run/tada, which is memory. Runs
# before Docker at each start, and in start.sh. It writes into existing files'
# directories, so a container sees a changed file without a restart.
set -euo pipefail
umask 077
[[ -s /etc/tada/secrets.sops.yaml ]] || { echo "no secrets yet"; exit 0; }

json=$(SOPS_AGE_KEY_FILE=/etc/tada/age.key sops decrypt --output-type json /etc/tada/secrets.sops.yaml)
# get <path> : one value; fails when it is missing
get() { jq --exit-status --raw-output --arg path "$1" 'getpath($path | split("/")) | strings' <<<"$json" || { echo "secrets.sops.yaml has no $1" >&2; return 1; }; }

# Nobody but root gets through this directory. Files below it can be read by the
# users of containers, which get only their own directory.
mkdir -p /run/tada/{env,config,secrets}
chmod 700 /run/tada
chmod 755 /run/tada/{env,config,secrets}

# file <directory/name> <value>
file() {
  local target=/run/tada/secrets/$1
  mkdir -p "$(dirname "$target")"
  chmod 755 "$(dirname "$target")"
  printf '%s\n' "$2" >"$target.new"
  chmod "${3:-444}" "$target.new"
  [[ -z ${4:-} ]] || chown "$4" "$target.new"
  mv "$target.new" "$target"
}

# env <service> <line>... : start.sh restarts a service when its file changes
env_file() {
  local name=$1
  shift
  printf '%s\n' "$@" >"/run/tada/env/$name.env.new"
  mv "/run/tada/env/$name.env.new" "/run/tada/env/$name.env"
}

# Each role has its own; no service gets that of the superuser.
declare -A postgres
for role in tada_migrator tada_audit tada_api tada_orchestrator_worker tada_model_gateway tada_mcp_gateway tada_backlog_tools tada_integrations temporal forgejo dex; do
  value=$(get "postgres/$role")
  # It becomes part of an address.
  [[ $value =~ ^[A-Za-z0-9]+$ ]] || { echo "postgres/$role: only letters and digits" >&2; exit 1; }
  file "postgres/$role" "$value"
  postgres[$role]=$value
done
database() { echo "DATABASE_URL=postgres://$1:${postgres[$1]}@postgres:5432/tada?sslmode=disable"; }
# A role that is missing here cannot log in, such as that of a service which the pilot does not have.
passwords=()
for role in "${!postgres[@]}"; do
  [[ $role != tada_* ]] || passwords+=("${role^^}_PASSWORD=${postgres[$role]}")
done
mapfile -t passwords < <(printf '%s\n' "${passwords[@]}" | sort) # always the same file, or start.sh sees a change
env_file postgres-databases "${passwords[@]}"
value=$(get postgres/superuser); env_file postgres "POSTGRES_PASSWORD=$value"
env_file migrations "GOOSE_DBSTRING=postgres://tada_migrator:${postgres[tada_migrator]}@postgres:5432/tada?sslmode=disable"
value=${postgres[temporal]}
env_file temporal "POSTGRES_PWD=$value"
env_file temporal-schema "SQL_PASSWORD=$value"
value=${postgres[forgejo]}; env_file forgejo "FORGEJO__database__PASSWD=$value"
root=$(get minio/root); worker=$(get minio/orchestrator-worker); copier=$(get minio/audit-copier); reader=$(get minio/api)
env_file minio "MINIO_ROOT_USER=tada" "MINIO_ROOT_PASSWORD=$root" "MC_HOST_local=http://tada:$root@127.0.0.1:9000" \
  "ORCHESTRATOR_WORKER_SECRET_KEY=$worker" "AUDIT_COPIER_SECRET_KEY=$copier" "API_SECRET_KEY=$reader"
env_file audit-copier "$(database tada_audit)" "S3_SECRET_KEY=$copier"
client=$(get dex_client); id=$(get github/client_id); secret=$(get github/client_secret); password=${postgres[dex]}
env_file dex "DEX_DATABASE_PASSWORD=$password" "DEX_CLIENT_SECRET=$client" "GITHUB_CLIENT_ID=$id" "GITHUB_CLIENT_SECRET=$secret"
# Who may sign the definitions (ADR-0036). Only public keys, from `pilot secrets`.
# The hash restarts api and the worker when the file changes: they read it at their
# start. Without the file, nothing is copied, no run begins, and DefinitionsUnknown fires.
mkdir -p /run/tada/secrets/definitions
chmod 755 /run/tada/secrets/definitions
signing=()
if [[ -s /etc/tada/definition-signers ]]; then
  file definitions/signers "$(cat /etc/tada/definition-signers)"
  signing=("DEFINITION_SIGNERS=/run/definitions/signers" "DEFINITION_SIGNERS_SHA256=$(sha256sum /etc/tada/definition-signers | cut -d' ' -f1)")
fi
env_file api "$(database tada_api)" "OIDC_CLIENT_SECRET=$client" "S3_SECRET_KEY=$reader" "${signing[@]}"
env_file model-gateway "$(database tada_model_gateway)"
env_file mcp-gateway "$(database tada_mcp_gateway)"
env_file backlog-tools "$(database tada_backlog_tools)"
# hook.key: agentgateway shows it to mcp-gateway. backlog.key: both show it to
# backlog-tools, which has only this one.
hook=$(get mcp_keys/hook.key); file mcp-keys/hook.key "$hook"
backlog=$(get mcp_keys/backlog.key); file mcp-keys/backlog.key "$backlog"
file backlog-tools/backlog.key "$backlog"
bot=$(get forgejo/bot_token); admin=$(get forgejo/run_admin_token)
env_file orchestrator-worker "$(database tada_orchestrator_worker)" "S3_SECRET_KEY=$worker" "FORGEJO_TOKEN=$bot" "FORGEJO_RUN_ADMIN_TOKEN=$admin" "${signing[@]}"
env_file integrations "$(database tada_integrations)" "FORGEJO_TOKEN=$bot"
value=$(get grafana_admin); env_file grafana "GF_SECURITY_ADMIN_PASSWORD=$value"
value=$(get backup/password)
key=$(get backup/s3_access_key); secret=$(get backup/s3_secret_key)
env_file backup "RESTIC_PASSWORD=$value" "AWS_ACCESS_KEY_ID=$key" "AWS_SECRET_ACCESS_KEY=$secret"

# For the check of the protected paths; both tokens can only read. A file from
# before has none, and the check then fails with a word about it.
if github=$(get protection/github_token 2>/dev/null) && forgejo=$(get protection/forgejo_token 2>/dev/null); then
  env_file protection "GITHUB_TOKEN=$github" "FORGEJO_TOKEN=$forgejo"
else
  rm -f /run/tada/env/protection.env
fi

value=$(get alerts/smtp_password); file alerts/smtp_password "$value"
value=$(get alerts/heartbeat_url); file alerts/heartbeat_url "$value"
value=$(get run_token/private.pem); file run-token-private/private.pem "$value"
value=$(get run_token/public.pem); file run-token-public/public.pem "$value"
# Whoever has it can write to the products. 65532 is the user of integrations.
value=$(get github_app/private.pem); file github-app/private.pem "$value" 400 65532:65532
for name in temporal orchestrator-worker temporal-namespace temporal-ui; do
  for part in ca.crt tls.crt tls.key; do
    value=$(get "temporal_certificates/$name/$part")
    file "temporal-certificates/$name/$part" "$value"
  done
done
# Providers without a key are left out, and a removed key disappears.
mkdir -p /run/tada/secrets/provider-keys
chmod 755 /run/tada/secrets/provider-keys
for old in /run/tada/secrets/provider-keys/*.key; do
  name=$(basename "$old" .key)
  jq --exit-status --arg name "$name" '.provider_keys[$name] // "" | length > 0' <<<"$json" >/dev/null || rm -f "$old"
done
while read -r name; do
  value=$(get "provider_keys/$name")
  file "provider-keys/$name.key" "$value"
done < <(jq --raw-output '.provider_keys // {} | to_entries[] | select(.value | length > 0) | .key' <<<"$json")

# The key was made on this server and is not in the SOPS file. ssh wants its
# user to own it; 65532 is the user of the worker's image.
file worker-ssh/id_ed25519 "$(cat /etc/tada/ssh/worker)" 400 65532:65532
file worker-ssh/known_hosts "$(cat /etc/tada/ssh/known_hosts)"

# Not a secret, but in memory too, so it has to be made at each start.
source /etc/tada/pilot.env
config=$(</opt/tada/deploy/pilot/platform/config/alertmanager.yaml)
for name in ALERT_SMTP_HOST ALERT_SMTP_USER ALERT_FROM ALERT_TO; do
  config=${config//@$name@/${!name:?$name is not set in pilot.env}}
done
printf '%s\n' "$config" >/run/tada/config/alertmanager.yaml
chmod 644 /run/tada/config/alertmanager.yaml
