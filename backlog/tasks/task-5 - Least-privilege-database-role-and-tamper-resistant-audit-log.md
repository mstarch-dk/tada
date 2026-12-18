---
id: TASK-5
title: Least-privilege database role and tamper-resistant audit log
status: To Do
assignee: []
created_date: '2026-12-18T13:21:00Z'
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
- [ ] #1 The services of tada connect with a role that is not a superuser and cannot reach the databases of Temporal and Forgejo
- [ ] #2 Migrations use a separate role, and creating the extension works in compose, kind and a hosted environment
- [ ] #3 UPDATE, DELETE and TRUNCATE on the audit tables fail with the role of the services, shown by a test
- [ ] #4 Audit entries are copied to storage where the services cannot change or delete them
- [ ] #5 docs/environments.md describes the result and no longer lists it as undecided
<!-- AC:END -->
