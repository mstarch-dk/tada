#!/usr/bin/env bash
# Run the pinned Terraform in a container, so that nothing has to be installed.
# State, variables and plans are in your private directory, $PILOT_DIR.
# Usage: PILOT_DIR=~/tada-pilot deploy/pilot/terraform/terraform.sh plan|apply|output ...
#
# HCLOUD_TOKEN comes from operator.sops.yaml in that directory; see
# docs/runbooks/change-pilot-secrets.md.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"
IMAGE=hashicorp/terraform:1.17.3@sha256:6d6999dfef9c3b8c2e2b34bd13cd8c5f856b17565933d505c62add4893891a0f

: "${PILOT_DIR:?the private directory of the pilot}"
PILOT_DIR=$(realpath "$PILOT_DIR")
[[ -f $PILOT_DIR/terraform.tfvars ]] || { echo "$0: $PILOT_DIR/terraform.tfvars is missing; start from terraform.tfvars.example" >&2; exit 1; }
command=${1:?usage: $0 plan|apply|output|...}
shift

docker=(docker run --rm --interactive --user "$(id -u):$(id -g)" --env HCLOUD_TOKEN --env TF_DATA_DIR=/pilot/.terraform
  --volume "$PWD:/code:ro" --volume "$PILOT_DIR:/pilot" --workdir /code)
if [[ -t 0 ]]; then docker+=(--tty); fi
"${docker[@]}" "$IMAGE" init -input=false -lockfile=readonly -backend-config=path=/pilot/terraform.tfstate >/dev/null
case $command in
  plan | apply | destroy | refresh) set -- -var-file=/pilot/terraform.tfvars "$@" ;;
esac
"${docker[@]}" "$IMAGE" "$command" "$@"
