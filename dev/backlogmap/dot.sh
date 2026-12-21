#!/usr/bin/env bash
# Lay out a Graphviz graph: DOT on stdin, SVG on stdout. Graphviz runs in a
# container without network, built from the pinned Alpine in the Dockerfile.
# Usage: dev/backlogmap/dot.sh < graph.dot > graph.svg
set -euo pipefail

TAG=tada-backlogmap-dot:local
cd "$(dirname "${BASH_SOURCE[0]}")"
docker build --quiet --tag "$TAG" . >/dev/null
exec docker run --rm --interactive --network none --read-only --tmpfs /tmp \
  --env HOME=/tmp --cap-drop ALL --security-opt no-new-privileges "$TAG" -Tsvg
