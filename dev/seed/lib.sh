# Shared by seed.sh and check.sh; not run by itself.
# shellcheck shell=bash
# shellcheck disable=SC2034 # the variables are used by those scripts

# The same organisation name on both instances, so a staging repository has the
# same full name as the product repository it belongs to.
ORG=acme
ADMIN=tada-admin
ADMIN_PASSWORD=tada-admin # local development only, like the logins in compose.yaml
BOT=tada-bot
TOKEN_NAME=tada-seed
# dev/kind/app.sh sets these to seed the cluster instead of compose.
ENV_FILE=${SEED_ENV_FILE:-$ROOT/dev/.env.forgejo}
FORGEJO_ADDRESS=${SEED_FORGEJO_URL:-http://localhost:3000}
GITHUB_STANDIN_ADDRESS=${SEED_GITHUB_STANDIN_URL:-http://localhost:3001}

die() {
  echo "$0: $*" >&2
  exit 1
}

for tool in curl git jq; do
  command -v "$tool" >/dev/null || die "$tool is not installed"
done

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# use <instance> : select the Forgejo that the functions below talk to
use() {
  INSTANCE=$1
  case $1 in
    forgejo) URL=$FORGEJO_ADDRESS PREFIX=FORGEJO LAYER=staging ;;
    github-standin) URL=$GITHUB_STANDIN_ADDRESS PREFIX=GITHUB_STANDIN LAYER=product ;;
    *) die "unknown instance $1" ;;
  esac
  as_admin
}

# Credentials are passed to curl on a file descriptor, not as arguments, which
# other processes can see.
as_admin() { AUTH="user = \"$ADMIN:$ADMIN_PASSWORD\""; }
as_token() { AUTH="header = \"Authorization: token $1\""; }

# in_forgejo <command...> : run a command in the container of the instance.
# SEED_EXEC is a program that does the same for another environment; it gets the
# instance as its first argument.
in_forgejo() {
  if [[ -n ${SEED_EXEC-} ]]; then
    "$SEED_EXEC" "$INSTANCE" "$@"
  else
    docker compose -f "$ROOT/dev/compose/compose.yaml" exec -T "$INSTANCE" "$@"
  fi
}

# request <method> <path> [json] : set STATUS and BODY
request() {
  local args=(--silent --show-error --request "$1" --output "$work/body" --write-out '%{http_code}')
  if (($# > 2)); then args+=(--header 'Content-Type: application/json' --data-binary @-); fi
  STATUS=$(curl "${args[@]}" --config <(echo "$AUTH") "$URL/api/v1$2" <<<"${3-}") ||
    die "$INSTANCE does not answer on $URL; run 'make dev-up' first"
  BODY=$(<"$work/body")
}

# api <method> <path> [json] : like request, but an error status ends the script
api() {
  request "$@"
  ((STATUS < 400)) || die "$INSTANCE: $1 $2 returned $STATUS: $BODY"
}

# exists <path>
exists() {
  request GET "$1"
  case $STATUS in
    200 | 204) return 0 ;;
    404) return 1 ;;
    *) die "$INSTANCE: GET $1 returned $STATUS: $BODY" ;;
  esac
}

# env_get <name> : the value in ENV_FILE, or nothing
env_get() {
  if [[ -f $ENV_FILE ]]; then sed -n "s/^$1=//p" "$ENV_FILE"; fi
}

# token_works <token> <user>
token_works() {
  [[ -n $1 ]] || return 1
  as_token "$1"
  request GET /user
  as_admin
  [[ $STATUS == 200 && $(jq -r .login <<<"$BODY") == "$2" ]]
}
