# Port forwards that end with the script; source it after lib.sh.
# shellcheck shell=bash

FORWARD_DIR=$(mktemp -d)

# forward <service> <port> : print a free local port that leads to the service
forward() { forward_to "service/$1" "$2"; }
# forward_pod <pod> <port> : the same for a pod, also for ports that no Service has
forward_pod() { forward_to "pod/$1" "$2"; }

forward_to() {
  local log=$FORWARD_DIR/${1//\//-}-$2 port
  keep_open "$1" "$2" "$log" >>"$log" 2>&1 &
  echo $! >"$log.pid"
  for _ in {1..100}; do
    port=$(sed -nE 's/^Forwarding from 127\.0\.0\.1:([0-9]+) .*/\1/p' "$log" | head -n 1)
    if [ -n "$port" ]; then
      echo "$port"
      return
    fi
    sleep 0.1
  done
  die "cannot reach $1: $(<"$log")"
}

# keep_open opens a forward again on the same port when it ends. kubectl ends it
# when the service resets one connection, as Temporal does with a client without
# a certificate, and later tests need it.
keep_open() {
  local port='' child
  trap 'kill "$child" 2>/dev/null; exit' TERM
  while kill -0 $$ 2>/dev/null; do # until the script has ended, however it did
    "$KUBECTL" --context "$CONTEXT" --namespace "$DEPS_NAMESPACE" port-forward "$1" "$port:$2" &
    child=$!
    wait "$child" || true
    port=$(sed -nE 's/^Forwarding from 127\.0\.0\.1:([0-9]+) .*/\1/p' "$3" | head -n 1)
    [ -n "$port" ] || return 0 # it never worked: the log says why
    sleep 0.2
  done
}

stop_forwards() {
  local file
  for file in "$FORWARD_DIR"/*.pid; do
    if [ -e "$file" ]; then kill "$(<"$file")" 2>/dev/null || true; fi
  done
  rm -rf "$FORWARD_DIR"
}
trap stop_forwards EXIT
