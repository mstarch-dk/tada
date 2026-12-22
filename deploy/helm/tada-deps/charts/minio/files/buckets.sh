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

# Copies of the audit log (threat T28). Nobody can change or delete an object
# before its time is over, except the administrator with a special request in the
# mode governance. Object lock can only be set when a bucket is made. A change of
# AUDIT_LOG_RETENTION counts for objects that are written after it.
mc mb --ignore-existing --with-lock local/audit-log
# shellcheck disable=SC2086 # two words: the mode and the time
mc retention set --default ${AUDIT_LOG_RETENTION:-governance 30d} local/audit-log >/dev/null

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

# It also deletes what has expired (internal/recordeddata), and lists it for that.
user orchestrator-worker "${ORCHESTRATOR_WORKER_SECRET_KEY:-}" "$(allow artifacts PutObject GetObject DeleteObject), $(allow 'recorded-activities/*/agent-events' PutObject), $(allow recorded-activities DeleteObject), "'{"Effect": "Allow", "Action": ["s3:ListBucket"], "Resource": ["arn:aws:s3:::artifacts", "arn:aws:s3:::recorded-activities"]}'
user model-gateway "${MODEL_GATEWAY_SECRET_KEY:-}" "$(allow recorded-activities PutObject GetObject)"
# Only what a person sees: the changes (internal/promotion) and the reports of the
# gates (internal/overview, ADR-0035). No patches, baselines or transcripts.
user api "${API_SECRET_KEY:-}" "$(allow artifacts/changes GetObject), $(allow 'artifacts/*/gates' GetObject)"
# Without a right to delete, and to set a shorter time.
user audit-copier "${AUDIT_COPIER_SECRET_KEY:-}" "$(allow audit-log PutObject GetObject GetObjectVersion), "'{"Effect": "Allow", "Action": ["s3:ListBucketVersions", "s3:GetBucketObjectLockConfiguration"], "Resource": ["arn:aws:s3:::audit-log"]}'
