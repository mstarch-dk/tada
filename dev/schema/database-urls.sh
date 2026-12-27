# The addresses of tada's database for each role, with the local passwords of
# compose and kind. Source it; docs/environments.md describes the roles.
# shellcheck shell=bash

# database_urls <host:port> : set them for the commands that follow.
# $DATABASE_URL has the rights of all services together, for tests that play
# several of them. The one of a single service is, for example,
# $MODEL_GATEWAY_DATABASE_URL.
database_urls() {
  local service name
  export DATABASE_URL="postgres://tada_service:tada-service@$1/tada?sslmode=disable"
  for service in api orchestrator-worker model-gateway mcp-gateway backlog-tools integrations; do
    name=${service//-/_}
    export "${name^^}_DATABASE_URL=postgres://tada_$name:tada-$service@$1/tada?sslmode=disable"
  done
  export MIGRATE_DATABASE_URL="postgres://tada_migrator:tada-migrator@$1/tada?sslmode=disable"
  export AUDIT_DATABASE_URL="postgres://tada_audit:tada-audit@$1/tada?sslmode=disable"
  export ADMIN_DATABASE_URL="postgres://tada:tada@$1/tada?sslmode=disable"
}
