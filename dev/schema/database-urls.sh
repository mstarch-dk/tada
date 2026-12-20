# The addresses of tada's database for each role, with the local passwords of
# compose and kind. Source it; docs/environments.md describes the roles.
# shellcheck shell=bash

# database_urls <host:port> : set them for the commands that follow
database_urls() {
  export DATABASE_URL="postgres://tada_service:tada-service@$1/tada?sslmode=disable"
  export MIGRATE_DATABASE_URL="postgres://tada_migrator:tada-migrator@$1/tada?sslmode=disable"
  export AUDIT_DATABASE_URL="postgres://tada_audit:tada-audit@$1/tada?sslmode=disable"
  export ADMIN_DATABASE_URL="postgres://tada:tada@$1/tada?sslmode=disable"
}
