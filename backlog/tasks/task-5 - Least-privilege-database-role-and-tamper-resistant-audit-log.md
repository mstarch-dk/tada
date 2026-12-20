---
id: TASK-5
title: Least-privilege database role and tamper-resistant audit log
status: Done
assignee:
  - '@claude'
created_date: '2026-12-18T13:21:00Z'
updated_date: '2026-12-20T17:16:00Z'
labels:
  - security
dependencies:
  - TASK-1.15
references:
  - docs/threat-model.md
  - plans/01-platform-plan-v3.md
priority: medium
type: feature
ordinal: 34000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The role tada is a superuser of Postgres in every environment, because the first migration creates the extension vector. The audit log will be append-only by agreement only, so a compromised service could rewrite it, and reach the databases of Temporal and Forgejo. Needed before staging, where docs/environments.md already lists the role as undecided. Open item O5 of the threat model; threat T28.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The services of tada connect with a role that is not a superuser and cannot reach the databases of Temporal and Forgejo
- [x] #2 Migrations use a separate role, and creating the extension works in compose, kind and a hosted environment
- [x] #3 UPDATE, DELETE and TRUNCATE on the audit tables fail with the role of the services, shown by a test
- [x] #4 Audit entries are copied to storage where the services cannot change or delete them
- [x] #5 docs/environments.md describes the result and no longer lists it as undecided
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Script of the administrator, files/roles.sh in the Postgres chart and shared by compose, kind and a hosted environment: creates the extension vector and the roles tada_migrator (owns the database), tada_service and tada_audit, gives existing tables to tada_migrator, and closes every other database to them. Safe to repeat; runs at each start of compose, so existing volumes are updated without a reset.
2. Migration 00008 (next free number after 12.10): rights of tada_service on all tables, also later ones by default; only INSERT and SELECT on events, approvals, gate_results and run_manifests; no say over id and time of an event. tada_audit may only read events.
3. Use the roles in compose, the charts, dev/kind, the Makefile and the throwaway test stacks: migrations as tada_migrator, services and the tests of their code as tada_service.
4. New service audit-copier with a role and a storage user of its own: copies events in order to the bucket audit-log with object lock; the command verify compares the copy with the database.
5. Tests: rights, default rights on new tables, hosted case and an existing database (migrations-test); copier, late commits, changed rows and object lock (audit-test); rights of the running services (dev-e2e, kind-e2e).
6. Documentation: environments, threat model, services, schema, dev-setup, ADR-0009, a runbook for the audit log with how strong the guarantee is.
7. Wait for 12.10, merge main, renumber, make check, pull request.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built: roles.sh, migration 00008, audit-copier with verify, tests and documentation. Tried on throwaway stacks: a compose volume from before the roles is updated without loss, and a branch without this change still works on it afterwards. Nothing was started on the shared stacks yet: migration 00008 must not be there before 00007 of 12.10 [Fixed bug-fix flow]. Left: merge main after 12.10, renumber if needed, make check, pull request.

All checks passed on 455b589, with main up to 91dd22a merged in. Criterion 2 for a hosted environment is shown on an empty Postgres where an administrator runs roles.sh and all migrations run without a superuser; there is no real hosted environment yet.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Services connect as tada_service and migrations run as tada_migrator; neither is a superuser or reaches another database. events, approvals, gate_results and run_manifests can only be added to by services. The new service audit-copier copies events to a bucket with object lock, and its command verify finds what was changed in the database. Existing databases are updated without loss by make dev-up or make kind-app. Whoever has the migration role can still change the log, which only the copy shows. Left for others: how long copies are kept (TASK-3), and an alert when the copying stops.
<!-- SECTION:FINAL_SUMMARY:END -->
