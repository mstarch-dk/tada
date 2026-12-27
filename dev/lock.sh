#!/usr/bin/env bash
# Run a command while no other worktree changes the same shared stack. This
# machine has one compose stack and one kind cluster for all worktrees. The
# lock ends with the command, also when it fails or is killed. It does not know
# about work by hand on a running stack.
# "suite" is for the tests on throwaway containers. They do not disturb each
# other, but too many at once overload the machine, so only TADA_SUITES of them
# (2 if not set) run at the same time, over all worktrees. "quick" is for those
# that need only a Postgres and take seconds. They have TADA_QUICK places (2 if
# not set) of their own, so that they do not wait behind a suite of half an hour.
# Usage: dev/lock.sh compose|kind|suite|quick command...   (the make targets do this)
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
file=$dir/$stack.lock
if [[ $stack == suite || $stack == quick ]]; then
  places=${TADA_SUITES:-2} setting=TADA_SUITES what="test suite" late="no place for a test suite after 60 minutes"
  [[ $stack == suite ]] || places=${TADA_QUICK:-2} setting=TADA_QUICK what="quick check" late="no place for a quick check after 60 minutes"
  [[ $places =~ ^[1-9][0-9]*$ ]] || { echo "$0: $setting must be a number from 1, not '$places'" >&2; exit 2; }
  # take_place sets lock and file to the first free place.
  take_place() {
    local i
    for ((i = 1; i <= places; i++)); do
      file=$dir/$stack-$i.lock
      exec {lock}>>"$file"
      flock --nonblock "$lock" && return
      exec {lock}>&-
    done
    return 1
  }
  if ! take_place; then
    echo "Waiting for a place for a $what, $places in use:" >&2
    for ((i = 1; i <= places; i++)); do echo "  $(<"$dir/$stack-$i.lock")" >&2; done
    since=$SECONDS got=yes
    # Longer than for a stack: several suites can be ahead of this one.
    until take_place; do
      ((SECONDS - since < 3600)) || { got=no; break; }
      sleep 1
    done
    echo "Waited $((SECONDS - since)) s for a place for a $what" >&2 # dev/checktimes reads this
    [[ $got == yes ]] || { echo "$0: $late" >&2; exit 1; }
  fi
elif exec {lock}>>"$file" && ! flock --nonblock "$lock"; then
  echo "Waiting for the $stack stack, in use by $(<"$dir/$stack.lock")" >&2
  since=$SECONDS got=yes
  flock --timeout 1800 "$lock" || got=no
  echo "Waited $((SECONDS - since)) s for the $stack stack" >&2 # dev/checktimes reads this
  [[ $got == yes ]] || { echo "$0: the $stack stack is still in use after 30 minutes" >&2; exit 1; }
fi
echo "$PWD since $(date +%T)" >"$file"
# The command does not inherit the lock, so a process it leaves behind does not keep it.
"$@" {lock}>&-
