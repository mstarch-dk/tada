# Port forwards that end with the script; source it after lib.sh.
# shellcheck shell=bash

FORWARD_DIR=$(mktemp -d)

# forward <service> <port> : print a free local port that leads to the service
forward() {
  local log=$FORWARD_DIR/$1 port
  "$KUBECTL" --context "$CONTEXT" --namespace "$DEPS_NAMESPACE" \
    port-forward "service/$1" ":$2" >"$log" 2>&1 &
  echo $! >"$log.pid"
  for _ in {1..100}; do
    port=$(sed -nE 's/^Forwarding from 127\.0\.0\.1:([0-9]+) .*/\1/p' "$log")
    if [ -n "$port" ]; then
      echo "$port"
      return
    fi
    sleep 0.1
  done
  die "cannot reach service $1: $(<"$log")"
}

stop_forwards() {
  local file
  for file in "$FORWARD_DIR"/*.pid; do
    if [ -e "$file" ]; then kill "$(<"$file")" 2>/dev/null || true; fi
  done
  rm -rf "$FORWARD_DIR"
}
trap stop_forwards EXIT
