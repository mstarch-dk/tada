#!/bin/sh
# Creates or upgrades the Temporal schema. Safe to repeat: setup-schema only
# creates the version tables, and update-schema applies what is missing.
set -eu

for name in temporal visibility; do
	db=temporal
	[ "$name" = visibility ] && db=temporal_visibility
	temporal-sql-tool --db "$db" setup-schema -v 0.0
	temporal-sql-tool --db "$db" update-schema -d "/etc/temporal/schema/postgresql/v12/$name/versioned"
done
