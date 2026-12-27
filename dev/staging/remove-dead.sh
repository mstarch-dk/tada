#!/usr/bin/env bash
# Remove the throwaway stacks of suites that were killed, with their sandboxes.
# Each keeps networks, and Docker has addresses for about 30 of them.
# The name of a stack ends with the process that started it, so a stack is dead
# when that process is gone. Only names of this form are looked at: not the
# local stack, not the pilot's rehearsal, and nothing of another project.
# Usage: dev/staging/remove-dead.sh   (with-forgejos.sh and with-mirror.sh do this first)
set -euo pipefail

# alive <process> : it still is one of our scripts, because numbers are used again
alive() { tr '\0' ' ' 2>/dev/null <"/proc/$1/cmdline" | grep -qE 'with-(forgejos|mirror)\.sh'; }

# Without /proc (macOS), nobody can say what is dead.
[[ -r /proc/self/cmdline ]] || exit 0

numbers() { sed -nE 's/^tada(-staging-test-|-environment-|\.flow-|\.env-)([0-9]+)[-_.].*$/\2/p' | sort -u; }
{ docker ps --all --format '{{.Names}}'; docker network ls --format '{{.Name}}'; docker volume ls --format '{{.Name}}'; } | numbers |
  while read -r pid; do
    ! alive "$pid" || continue
    echo "Removing what the killed suite $pid left behind" >&2
    names() { grep -E "^tada(-staging-test-|-environment-|\.flow-|\.env-)$pid[-_.]" || true; }
    # Another suite can do the same at this moment, so a missing thing is fine.
    docker ps --all --format '{{.Names}}' | names | xargs --no-run-if-empty docker rm --force --volumes >/dev/null 2>&1 || true
    docker network ls --format '{{.Name}}' | names | xargs --no-run-if-empty docker network rm >/dev/null 2>&1 || true
    docker volume ls --format '{{.Name}}' | names | xargs --no-run-if-empty docker volume rm >/dev/null 2>&1 || true
  done
