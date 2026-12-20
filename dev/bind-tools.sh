# shellcheck shell=bash
# Put the pinned tools from tools.mk (kubectl, helm, kind and the others) on the
# PATH of this shell only. Nothing outside it changes; a new terminal is clean.
# Source it again after a version in tools.mk changed.
# Usage: source dev/bind-tools.sh   (bash, from any folder)

if [ "${BASH_SOURCE[0]}" = "$0" ]; then
  echo "This changes the PATH of your shell, so it must be sourced: source $0" >&2
  exit 1
fi

# A function with local variables, because a sourced script shares the names of
# your shell. No `set -e` for the same reason: it would close your terminal.
_tada_bind_tools() {
  local root dirs missing rest
  root=$(cd "$(dirname "$1")/.." && pwd) || return 1
  # make knows the versions, and that worktrees use the .tools/ of the main checkout.
  # shellcheck disable=SC2016
  dirs=$(make -s --no-print-directory -C "$root" \
    --eval 'bind-tools-dirs: ; @printf "%s\n" $(patsubst %/,%,$(dir $(TOOLS)))' bind-tools-dirs) || return 1
  # shellcheck disable=SC2016
  missing=$(make -s --no-print-directory -C "$root" \
    --eval 'bind-tools-missing: ; @echo $(notdir $(filter-out $(wildcard $(TOOLS)),$(TOOLS)))' bind-tools-missing) || return 1

  # Drop what an earlier run added, so that old versions do not pile up.
  rest=$(printf '%s\n' "$PATH" | tr ':' '\n' | grep -vF "$(dirname "${dirs%%$'\n'*}")/" | paste -sd: -)
  PATH=$(printf '%s\n' "$dirs" | paste -sd: -):$rest
  export PATH

  echo "The tools from tools.mk are on the PATH of this shell."
  [ -z "$missing" ] || echo "Not installed yet: $missing. Run 'make tools'." >&2
}

_tada_bind_tools "${BASH_SOURCE[0]}"
unset -f _tada_bind_tools
