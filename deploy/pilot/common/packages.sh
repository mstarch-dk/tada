#!/usr/bin/env bash
# Install the software of a server, in the versions of versions.env. Can be
# repeated; run it again to update. Needs the internet.
# Usage: packages.sh platform|sandbox   (setup.sh runs it)
set -euo pipefail
role=$1
source "$(dirname "${BASH_SOURCE[0]}")/versions.env"
export DEBIAN_FRONTEND=noninteractive

timeout 10 bash -c '</dev/tcp/download.docker.com/443' 2>/dev/null ||
  { echo "no internet on this server; the sandbox server needs sandbox_maintenance = true for this" >&2; exit 1; }
apt-get update --quiet=2
apt-get install --quiet=2 --yes --no-install-recommends ca-certificates curl gpg jq nftables openssh-server >/dev/null

# Docker's own packages: the pilot runs the version that was tested.
key=/etc/apt/keyrings/docker.asc
mkdir -p /etc/apt/keyrings
curl -fsSL --retry 3 https://download.docker.com/linux/debian/gpg -o "$key.new"
found=$(gpg --show-keys --with-colons "$key.new" 2>/dev/null | awk -F: '/^fpr/ {print $10; exit}')
[[ $found == "$DOCKER_KEY_FINGERPRINT" ]] || { echo "the key of Docker's packages is $found" >&2; exit 1; }
mv "$key.new" "$key"
chmod 644 "$key"
echo "deb [signed-by=$key] https://download.docker.com/linux/debian trixie stable" >/etc/apt/sources.list.d/docker.list
apt-get update --quiet=2
docker=(docker-ce docker-ce-cli containerd.io docker-compose-plugin)
apt-mark unhold "${docker[@]}" >/dev/null 2>&1 || true
apt-get install --quiet=2 --yes --no-install-recommends --allow-downgrades \
  "docker-ce=5:$DOCKER_VERSION-1~debian.13~trixie" "docker-ce-cli=5:$DOCKER_VERSION-1~debian.13~trixie" \
  "containerd.io=$CONTAINERD_VERSION~debian.13~trixie" "docker-compose-plugin=$COMPOSE_VERSION-1~debian.13~trixie" \
  iptables prometheus-node-exporter >/dev/null
# So that an update of Debian's packages does not change them too.
apt-mark hold "${docker[@]}" >/dev/null

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
if [[ $role == sandbox ]]; then
  apt-get install --quiet=2 --yes --no-install-recommends nmap >/dev/null # for proof.sh
  dir=/opt/gvisor/$GVISOR_RELEASE
  if [[ ! -x $dir/runsc ]]; then
    apt-get install --quiet=2 --yes bzip2 >/dev/null
    curl -fsSL --retry 3 -o "$work/gvisor" "https://storage.googleapis.com/gvisor/releases/release/$GVISOR_RELEASE/x86_64/gvisor.tar.bz2"
    echo "$GVISOR_SHA512  $work/gvisor" | sha512sum --check --quiet
    mkdir -p "$dir"
    tar -xjf "$work/gvisor" --no-same-owner -C "$dir"
  fi
else
  apt-get install --quiet=2 --yes --no-install-recommends age restic wireguard-tools >/dev/null
  if ! echo "$SOPS_SHA256  /usr/local/bin/sops" | sha256sum --check --quiet --status 2>/dev/null; then
    curl -fsSL --retry 3 -o "$work/sops" "https://github.com/getsops/sops/releases/download/v$SOPS_VERSION/sops-v$SOPS_VERSION.linux.amd64"
    echo "$SOPS_SHA256  $work/sops" | sha256sum --check --quiet
    install -m 755 "$work/sops" /usr/local/bin/sops
  fi
fi
