#!/usr/bin/env bash
# Test the Docker sandboxes (internal/sandbox) with containers and networks of
# their own; the local stack is not touched. Needs Docker and the internet.
# SANDBOX_RUNTIME=runsc uses gVisor.
#
# With --ssh, the daemon is another one, in a privileged container that is
# reached over SSH, as the sandbox server will be. Keys and the configuration of
# ssh are temporary, and yours are not used.
# Usage: dev/sandbox/test.sh [--ssh] [-run <tests>]   (normally run as: make sandbox-test)
set -euo pipefail
cd "$(dirname "$0")/../.."

built=tada:sandbox-test # by name, because an ID can change on its way to another daemon
docker build --quiet --tag "$built" --file deploy/Dockerfile . >/dev/null
export SANDBOX_IMAGE=$built
ssh=
if [[ ${1:-} == --ssh ]]; then
  ssh=1
  shift
fi
test=("${GO:-go}" test -tags sandbox -count 1 -timeout 30m -v ./internal/sandbox/docker "$@")
if [[ -z $ssh ]]; then
  exec "${test[@]}"
fi

work=$(mktemp -d)
remote=tada-sandbox-remote-$$
cleanup() {
  ssh -F "$work/config" -O exit remote 2>/dev/null || true
  docker rm --force --volumes "$remote" >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT

gvisor=()
if [[ ${SANDBOX_RUNTIME:-runc} == runsc ]]; then
  runsc=$(docker info --format '{{(index .Runtimes "runsc").Path}}')
  gvisor=(--volume "$(dirname "$runsc"):$(dirname "$runsc"):ro" --env "RUNSC=$runsc")
fi
ssh-keygen -q -t ed25519 -N '' -f "$work/key"
docker build --quiet --tag tada-sandbox-remote --file dev/sandbox/remote.Dockerfile dev/sandbox >/dev/null
docker run --detach --privileged --name "$remote" --publish 127.0.0.1::22 "${gvisor[@]}" tada-sandbox-remote >/dev/null
docker exec -i "$remote" sh -c 'mkdir -p -m 700 /root/.ssh && cat >/root/.ssh/authorized_keys' <"$work/key.pub"
address=$(docker port "$remote" 22/tcp)
docker exec "$remote" sh -c 'until test -S /var/run/docker.sock; do sleep 1; done'
docker exec "$remote" cat /etc/ssh/ssh_host_ed25519_key.pub | sed "s/^/[127.0.0.1]:${address##*:} /" >"$work/known_hosts"

# The docker command has no option for the configuration of ssh, so it finds
# this ssh first. One connection is kept open and shared.
cat >"$work/config" <<CONFIG
Host *
  IdentityFile $work/key
  IdentitiesOnly yes
  UserKnownHostsFile $work/known_hosts
  StrictHostKeyChecking yes
  BatchMode yes
  ControlMaster ${SANDBOX_SSH_SHARED:-auto}
  ControlPath $work/%C
  ControlPersist 60
Host remote
  HostName 127.0.0.1
  Port ${address##*:}
  User root
CONFIG
mkdir "$work/bin"
printf '#!/bin/sh\nexec %s -F %s "$@"\n' "$(command -v ssh)" "$work/config" >"$work/bin/ssh"
chmod +x "$work/bin/ssh"
export PATH="$work/bin:$PATH" SANDBOX_HOST="ssh://root@127.0.0.1:${address##*:}"

for _ in $(seq 60); do
  if DOCKER_HOST=$SANDBOX_HOST docker version >/dev/null 2>&1; then break; fi
  sleep 1
done
docker save "$SANDBOX_IMAGE" | DOCKER_HOST=$SANDBOX_HOST docker load >/dev/null
echo "The daemon over SSH: $(DOCKER_HOST=$SANDBOX_HOST docker info --format '{{.Name}} {{.ServerVersion}} {{.ID}}'); here: $(docker info --format '{{.Name}} {{.ServerVersion}} {{.ID}}')"
"${test[@]}"
