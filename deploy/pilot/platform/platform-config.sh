# Runs in the container of Forgejo, which has git and curl; `pilot platform-config`
# sends it. Standard input is a token of an administrator, and then a tar file with
# the definitions. Makes the organisation tada and its repository platform-config
# with one commit, and gives the owner the rights there. The rules come afterwards,
# from cmd/protection.
# shellcheck shell=bash
# Usage: platform-config.sh <user of the owner in Forgejo>
set -euo pipefail
owner=$1
IFS= read -r token
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/repository"
tar -C "$work/repository" -xf -

# api <method> <path> [json] : prints the status; the answer is in $work/answer
api() {
  curl -sS -o "$work/answer" -w '%{http_code}' -X "$1" -H 'Content-Type: application/json' ${3:+--data "$3"} \
    --config <(printf 'header = "Authorization: token %s"\n' "$token") "http://127.0.0.1:3000/api/v1$2"
}
# must <status> <method> <path> [json]
must() {
  local want=$1 got
  shift
  got=$(api "$@")
  [[ $got == "$want" ]] || { echo "Forgejo: $1 $2: status $got: $(cat "$work/answer")" >&2; exit 1; }
}
if [[ $(api GET /repos/tada/platform-config/branches/main) == 200 ]]; then
  echo "tada/platform-config exists already, and stays as it is" >&2
else
  # It belongs to tada-run-admin and has no teams, so no other user has a right there.
  [[ $(api GET /orgs/tada) == 200 ]] || must 201 POST /orgs '{"username": "tada", "visibility": "private"}'
  cat >"$work/repository/README.md" <<'EOF'
# platform-config

What tada (Think, Architect, Develop, Assure) may do, and how it is judged. A change counts only once the owner has merged it and signed a version: `docs/runbooks/platform-config.md` in the repository of tada.
EOF
  export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_NAME=tada GIT_AUTHOR_EMAIL=tada@tada.example GIT_COMMITTER_NAME=tada GIT_COMMITTER_EMAIL=tada@tada.example
  git init --quiet --template= --object-format=sha1 --initial-branch=main "$work/repository"
  git -C "$work/repository" add --all
  git -C "$work/repository" commit --quiet --message 'The definitions of this version of tada'
  # It is there without a branch when an earlier start failed in its middle.
  [[ $(api GET /repos/tada/platform-config) == 200 ]] || must 201 POST /orgs/tada/repos '{"name": "platform-config", "private": true, "default_branch": "main"}'
  GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=http.extraHeader GIT_CONFIG_VALUE_0="Authorization: token $token" \
    git -C "$work/repository" push --quiet http://127.0.0.1:3000/tada/platform-config.git main
fi
# Nobody can approve a change of their own, and only an administrator of the
# repository can merge without an approval. The check of the rules notices a change
# of them. Forgejo leaves somebody without rights out of the lists of a rule.
must 204 PUT "/repos/tada/platform-config/collaborators/$owner" '{"permission": "admin"}'
