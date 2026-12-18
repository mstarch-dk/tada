#!/usr/bin/env bash
# Turn fixtures into git repositories: main plus the branches in branches/.
# The same fixture always gives the same commit ids.
# Usage: dev/fixtures/build.sh <output-dir> [fixture...]   (default: all fixtures)
set -euo pipefail

if (($# < 1)); then
  echo 'usage: dev/fixtures/build.sh <output-dir> [fixture...]' >&2
  exit 2
fi
mkdir -p "$1"
out=$(cd "$1" && pwd)
shift
cd "$(dirname "${BASH_SOURCE[0]}")"

# Keep the user's git configuration and the calling repository out of it.
unset "${!GIT_@}"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME='Fixture Author' GIT_AUTHOR_EMAIL=fixtures@example.com
export GIT_COMMITTER_NAME=$GIT_AUTHOR_NAME GIT_COMMITTER_EMAIL=$GIT_AUTHOR_EMAIL

# commit <repo> <day> : commit the index with the message on stdin
commit() {
  GIT_AUTHOR_DATE="2026-01-0${2}T12:00:00Z" GIT_COMMITTER_DATE="2026-01-0${2}T12:00:00Z" \
    git -C "$1" commit --quiet --file -
}

# message <patch> : the text before the diff
message() { sed '/^diff --git /,$d' "$1"; }

build() {
  local src=$PWD/$1 repo=$out/$1 tip=$PWD/$1/main-tip.patch patch branch
  if [[ ! -d $src/repo ]]; then
    echo "no fixture named '$1'" >&2
    return 1
  fi
  if [[ -e $repo ]]; then
    echo "$repo already exists" >&2
    return 1
  fi

  git init --quiet --template= --object-format=sha1 --initial-branch=main "$repo"
  # Adding from the source tree leaves out what its .gitignore lists.
  git --git-dir="$repo/.git" --work-tree="$src/repo" -c core.excludesFile=/dev/null add --all
  git -C "$repo" checkout-index --all --index

  # repo/ is the tip of main. Branches start one commit earlier, so that main
  # has moved on since.
  if [[ -f $tip ]]; then git -C "$repo" apply --index --reverse "$tip"; fi
  commit "$repo" 1 <<<'Initial commit'
  if [[ -d $src/branches ]]; then
    while IFS= read -r patch; do
      branch=${patch#"$src/branches/"}
      git -C "$repo" checkout --quiet -b "${branch%.patch}" main
      git -C "$repo" apply --index "$patch"
      message "$patch" | commit "$repo" 2
    done < <(find "$src/branches" -name '*.patch' | LC_ALL=C sort)
    git -C "$repo" checkout --quiet main
  fi
  if [[ -f $tip ]]; then
    git -C "$repo" apply --index "$tip"
    message "$tip" | commit "$repo" 3
  fi
  echo "$repo"
}

if (($# == 0)); then
  for dir in */repo; do set -- "$@" "${dir%/repo}"; done
fi
for name; do build "$name"; done
