#!/usr/bin/env bash
# Make the certificates with which Temporal and its clients know each other: an
# own CA, and for each name a directory with ca.crt, tls.crt and tls.key. What
# exists is kept, unless it ends within 30 days. Temporal accepts every client
# with a certificate of this CA, so only a service that needs Temporal gets one.
# Usage: deploy/temporal-certs.sh <directory> <client>...
# docs/runbooks/change-temporal-certificates.md says how to change them.
set -euo pipefail

(($# >= 2)) || { echo "usage: $0 <directory> <client>..." >&2; exit 2; }
# Only the owner can enter the directory. The files in it can be read by the
# user of a container, which has another number.
mkdir -p "$1"
chmod 700 "$1"
cd "$1"
shift

new_key() { openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$1" 2>/dev/null; }

if [[ ! -s ca.key || ! -s ca.crt ]]; then
  new_key ca.key
  chmod 600 ca.key
  openssl req -x509 -new -key ca.key -days 3650 -subj "/O=tada/CN=tada-temporal-ca" -out ca.crt \
    -addext basicConstraints=critical,CA:TRUE,pathlen:0 -addext keyUsage=critical,keyCertSign
fi

# certificate <name> <extended key usage> [subject alternative names]
certificate() {
  local dir=$1
  if openssl x509 -checkend $((30 * 86400)) -noout -in "$dir/tls.crt" >/dev/null 2>&1 &&
    openssl verify -CAfile ca.crt "$dir/tls.crt" >/dev/null 2>&1 && cmp -s ca.crt "$dir/ca.crt"; then
    return
  fi
  mkdir -p "$dir"
  new_key "$dir/tls.key"
  openssl req -new -key "$dir/tls.key" -subj "/O=tada/CN=$1" |
    openssl x509 -req -CA ca.crt -CAkey ca.key -days 365 -out "$dir/tls.crt" 2>/dev/null \
      -extfile <(printf '%s\n' basicConstraints=critical,CA:FALSE keyUsage=critical,digitalSignature \
        "extendedKeyUsage=$2" ${3:+"subjectAltName=$3"})
  cp ca.crt "$dir/ca.crt"
  chmod 755 "$dir"
  chmod 644 "$dir"/*
  echo "made the certificate of $1 for Temporal"
}

# The parts of the server are clients of each other.
certificate temporal serverAuth,clientAuth DNS:temporal,DNS:localhost
for client in "$@"; do certificate "$client" clientAuth; done
