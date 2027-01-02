#!/usr/bin/env bash
# Fetch the image of a service as an archive that keeps its checksum. Docker's
# own `docker save` does not: it writes a new manifest, so the image has another
# checksum where it arrives, and nobody finds it by the one of the environment.
# This takes the manifests as the registry has them, and the layers of linux/amd64.
# Usage: service-image.sh <crane> <name>[:<tag>]@sha256:<checksum>   (pilot ship runs it)
# Writes the archive, for `docker load`, to the standard output.
set -euo pipefail
crane=$1 image=$2
[[ $image =~ ^[a-z0-9][a-z0-9./_:-]*@sha256:[0-9a-f]{64}$ ]] || { echo "$image is not an image with its checksum" >&2; exit 1; }
name=${image%@*} digest=${image#*@}
if [[ ${name##*/} == *:* ]]; then name=${name%:*}; fi
# The full name, as Docker understands the short one.
first=${name%%/*}
if [[ $name != */* ]]; then
  name=docker.io/library/$name
elif [[ $first != *.* && $first != *:* && $first != localhost ]]; then
  name=docker.io/$name
fi
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
blobs=$work/blobs/sha256
mkdir -p "$blobs"
fetch() { "$crane" "$1" "$name@$2" >"$blobs/${2#sha256:}"; }

fetch manifest "$digest"
top=$blobs/${digest#sha256:}
manifest=$digest
if jq -e 'has("manifests")' "$top" >/dev/null; then
  manifest=$(jq -r 'first(.manifests[] | select(.platform.os == "linux" and .platform.architecture == "amd64")).digest // empty' "$top")
  [[ -n $manifest ]] || { echo "$image has nothing for linux/amd64, which the sandbox server needs" >&2; exit 1; }
  fetch manifest "$manifest"
fi
pids=()
while read -r blob; do fetch blob "$blob" & pids+=($!); done < <(jq -r '[.config.digest, .layers[].digest] | unique[]' "$blobs/${manifest#sha256:}")
for pid in "${pids[@]}"; do wait "$pid"; done
# The name of each file is what it must contain.
(cd "$blobs" && for file in *; do echo "$file  $file"; done | sha256sum --check --quiet) >&2

# With its checksum as the name, and not its tag: a newer version with the same
# tag would take the name away, and older snapshots still need this one.
jq -n --arg name "$name@$digest" --arg digest "$digest" --argjson size "$(stat -c %s "$top")" \
  --arg type "$(jq -r '.mediaType // if has("manifests") then "application/vnd.oci.image.index.v1+json" else "application/vnd.oci.image.manifest.v1+json" end' "$top")" \
  '{schemaVersion: 2, mediaType: "application/vnd.oci.image.index.v1+json",
    manifests: [{mediaType: $type, digest: $digest, size: $size, annotations: {"io.containerd.image.name": $name}}]}' >"$work/index.json"
echo '{"imageLayoutVersion": "1.0.0"}' >"$work/oci-layout"
tar -C "$work" -cf - oci-layout index.json blobs
