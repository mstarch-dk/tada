#!/usr/bin/env bash
# Run the end-to-end test against the services in the kind cluster.
# Usage: dev/kind/e2e.sh   (normally run as: make kind-e2e)
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh
source ./forward.sh

api=$(forward api 8080)
postgres=$(forward postgres 5432)
minio=$(forward minio 9000)
forgejo=$(forward forgejo 3000)

API_URL=http://localhost:$api S3_ENDPOINT=http://localhost:$minio FORGEJO_URL=http://localhost:$forgejo \
  DATABASE_URL="postgres://tada:tada@localhost:$postgres/tada?sslmode=disable" \
  FORGEJO_ENV_FILE=$FORGEJO_ENV_FILE ../e2e/run.sh
