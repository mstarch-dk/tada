#!/bin/sh
# Creates the default namespace if it does not exist.
set -eu

# The port opens slightly before the server can answer.
attempt=1
until temporal operator cluster health >/dev/null 2>&1; do
	if [ "$attempt" -ge 60 ]; then
		echo 'Temporal did not become healthy' >&2
		temporal operator cluster health
		exit 1
	fi
	attempt=$((attempt + 1))
	sleep 1
done

if ! temporal operator namespace describe --namespace default >/dev/null 2>&1; then
	temporal operator namespace create --namespace default --retention 72h
fi
