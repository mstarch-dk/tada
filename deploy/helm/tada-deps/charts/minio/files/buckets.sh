#!/bin/sh
# Creates the buckets for the kinds of data that plan v3 section 1 puts in
# object storage, and a user for each service with only the rights it needs.
# Existing buckets are left alone; users and rights are set again. Runs inside
# the minio container each time it starts.
set -eu

mc ready local

mc mb --ignore-existing \
	local/transcripts \
	local/recorded-activities \
	local/artifacts \
	local/snapshots

# user <name> <secret key> <statements> : a user without a secret key is not made
user() {
	if [ -z "$2" ]; then return; fi
	# On standard input, where other processes cannot see it.
	printf '%s\n%s\n' "$1" "$2" | mc admin user add local >/dev/null
	printf '{"Version": "2012-10-17", "Statement": [%s]}' "$3" | mc admin policy create local "$1" /dev/stdin >/dev/null
	case $(mc admin user info --json local "$1") in
	*"\"policyName\":\"$1\""*) ;;
	*) mc admin policy attach local "$1" --user "$1" >/dev/null ;;
	esac
	echo "user $1"
}

# allow <bucket or start of keys> <action>... : one statement, for the objects in it
allow() {
	resource="arn:aws:s3:::$1/*"
	shift
	actions=$(printf ',"s3:%s"' "$@")
	printf '{"Effect": "Allow", "Action": [%s], "Resource": ["%s"]}' "${actions#,}" "$resource"
}

user orchestrator-worker "${ORCHESTRATOR_WORKER_SECRET_KEY:-}" "$(allow artifacts PutObject GetObject), $(allow 'recorded-activities/*/agent-events' PutObject)"
user model-gateway "${MODEL_GATEWAY_SECRET_KEY:-}" "$(allow recorded-activities PutObject GetObject)"
