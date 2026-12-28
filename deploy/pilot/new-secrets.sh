#!/usr/bin/env bash
# Print a new secrets file for the platform server, with everything that can be
# made by chance, and "set-me" for what somebody else gives out. `pilot init`
# encrypts the output; nothing is written in plain text.
# Usage: deploy/pilot/new-secrets.sh <directory with certificates from deploy/temporal-certs.sh>
set -euo pipefail
certificates=$1

password() { openssl rand -hex 24; }
# block <indent> <text> : a text of several lines in YAML
block() {
  echo "|"
  while IFS= read -r line; do printf '%*s%s\n' "$1" '' "$line"; done <<<"$2"
}

signing=$(openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 2>/dev/null)
cat <<EOF
postgres:
  superuser: $(password)
  tada_migrator: $(password)
  tada_audit: $(password)
  tada_api: $(password)
  tada_orchestrator_worker: $(password)
  tada_model_gateway: $(password)
  tada_mcp_gateway: $(password)
  tada_backlog_tools: $(password)
  tada_integrations: $(password)
  temporal: $(password)
  forgejo: $(password)
  dex: $(password)
minio:
  root: $(password)
  orchestrator-worker: $(password)
  audit-copier: $(password)
  api: $(password)
mcp_keys:
  hook.key: $(password)
  backlog.key: $(password)
dex_client: $(password)
grafana_admin: $(password)
github:
  client_id: set-me
  client_secret: set-me
github_app:
  private.pem: set-me
forgejo:
  bot_token: set-me
  run_admin_token: set-me
protection:
  github_token: set-me
  forgejo_token: set-me
provider_keys:
  mistral: ""
  anthropic: ""
  hetzner: ""
  openscale: ""
alerts:
  smtp_password: set-me
  heartbeat_url: set-me
backup:
  password: $(password)
  s3_access_key: set-me
  s3_secret_key: set-me
run_token:
  private.pem: $(block 4 "$signing")
  public.pem: $(block 4 "$(openssl pkey -pubout <<<"$signing")")
temporal_certificates:
EOF
for name in temporal orchestrator-worker temporal-namespace temporal-ui; do
  echo "  $name:"
  for part in ca.crt tls.crt tls.key; do
    echo "    $part: $(block 6 "$(<"$certificates/$name/$part")")"
  done
done
