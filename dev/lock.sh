#!/usr/bin/env bash
# Run a command while no other worktree changes the same shared stack. This
# machine has one compose stack and one kind cluster for all worktrees. The
# lock ends with the command, also when it fails or is killed. It does not know
# about work by hand on a running stack.
# Usage: dev/lock.sh compose|kind command...   (the make targets do this)
set -euo pipefail

stack=$1
shift
# A command that has the lock may start others that want it.
case " ${TADA_LOCKS-} " in *" $stack "*) exec "$@" ;; esac
export TADA_LOCKS="${TADA_LOCKS-} $stack"

if ! command -v flock >/dev/null; then
  echo "$0: flock is not installed, so another worktree can disturb this run" >&2
  exec "$@"
fi

# Not in the repository or in TMPDIR: every worktree and session must find the same file.
dir=$HOME/.cache/tada
mkdir -p "$dir"
exec {lock}>>"$dir/$stack.lock"
if ! flock --nonblock "$lock"; then
  echo "Waiting for the $stack stack, in use by $(<"$dir/$stack.lock")" >&2
  since=$SECONDS got=yes
  flock --timeout 1800 "$lock" || got=no
  echo "Waited $((SECONDS - since)) s for the $stack stack" >&2 # dev/checktimes reads this
  [[ $got == yes ]] || { echo "$0: the $stack stack is still in use after 30 minutes" >&2; exit 1; }
fi
echo "$PWD since $(date +%T)" >"$dir/$stack.lock"
# The command does not inherit the lock, so a process it leaves behind does not keep it.
"$@" {lock}>&-
