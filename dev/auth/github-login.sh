#!/usr/bin/env bash
# Log in to tada with a real GitHub account, as on the pilot: the release build
# of api, the command line, and Dex, on a throwaway database. The local stack is
# not touched. dev/auth/README.md says what it needs first.
# Usage: dev/auth/github-login.sh   (normally run as: make github-login-test)
set -euo pipefail
cd "$(dirname "$0")/../.."

settings=dev/.env.github-login
[[ -r $settings ]] || { echo "$0: $settings does not exist; see dev/auth/README.md" >&2; exit 1; }
setting() { sed -n "s/^$1=//p" "$settings" | tr -d '\r'; }
for name in GITHUB_CLIENT_ID GITHUB_CLIENT_SECRET GITHUB_USER_ID; do
  [[ -n $(setting "$name") ]] || { echo "$0: $name is empty in $settings" >&2; exit 1; }
done

dir=$(mktemp -d)
api='' dex=''
stop() {
  [[ -z $api ]] || kill "$api" 2>/dev/null || true
  [[ -z $dex ]] || docker rm --force "$dex" >/dev/null
  rm -rf "$dir"
}
trap stop EXIT

go build -o "$dir/" ./cmd/api ./cmd/tada
dev/temporal-certs.sh # api does not start without one
image=$(sed -n 's/^ *image: *\(ghcr.io\/dexidp\/dex[^ ]*\).*/\1/p' dev/compose/compose.yaml)
dex=$(docker run --detach --publish 127.0.0.1:5557:5556 --env-file "$settings" \
  --volume "$PWD/dev/auth/github.yaml:/etc/dex/github.yaml:ro" "$image" dex serve /etc/dex/github.yaml)
AUTH=oidc OIDC_ISSUER=http://localhost:5557/dex OIDC_URL=http://localhost:5557/dex \
  OIDC_CLIENT_ID=tada OIDC_CLIENT_SECRET=tada-dev FIRST_ADMIN=github:$(setting GITHUB_USER_ID) \
  LISTEN=127.0.0.1:8086 TEMPORAL_ADDRESS=localhost:1 TEMPORAL_TLS=dev/.temporal-tls/api "$dir/api" 2>"$dir/api.log" &
api=$!
export TADA_API=http://127.0.0.1:8086 XDG_CONFIG_HOME=$dir/home # not your own sessions
for url in "$TADA_API/healthz" http://localhost:5557/dex/healthz; do
  curl --silent --fail --output /dev/null --retry 30 --retry-delay 1 --retry-all-errors "$url" ||
    { cat "$dir/api.log"; docker logs "$dex"; exit 1; } >&2
done

"$dir/tada" login || { echo "$0: the login failed" >&2; cat "$dir/api.log" >&2; exit 1; }
"$dir/tada" people
"$dir/tada" logout
if "$dir/tada" whoami 2>/dev/null; then
  echo "$0: still logged in after the logout" >&2
  exit 1
fi
echo "ok    logged in with GitHub as administrator, and out again"
