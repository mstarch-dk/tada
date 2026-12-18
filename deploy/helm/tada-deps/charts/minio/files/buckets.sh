#!/bin/sh
# Creates the buckets for the kinds of data that plan v3 section 1 puts in
# object storage. Existing buckets are left alone. Runs inside the minio
# container each time it starts.
set -eu

mc ready local

mc mb --ignore-existing \
	local/transcripts \
	local/recorded-activities \
	local/artifacts \
	local/snapshots
