---
id: TASK-42
title: >-
  Services have their own database roles, and connections between them are
  encrypted
status: To Do
assignee: []
created_date: '2026-12-26T11:02:28Z'
labels:
  - security
dependencies: []
references:
  - docs/threat-model.md
priority: medium
type: feature
ordinal: 128000
workflow_history:
  - at: '2026-12-26T11:02:29Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Threat T24. api, orchestrator-worker and model-gateway share one role in Postgres, so a flaw in one of them reaches all tables of tada. Connections to Postgres, MinIO and Forgejo are not encrypted, so whoever can read the network of the platform server reads passwords and code. Every certificate for Temporal gives all rights there, so a flaw in api can send any signal. All three were left open when TASK-4 [Internal services] and TASK-5 [Audit log] were done.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each service has a role in Postgres with only the rights that it needs, and a test tries for each what it must not do
- [ ] #2 It is decided in an ADR, for the pilot and for a cluster, which connections are encrypted and whether Temporal gets an authoriser, and what was decided is built
- [ ] #3 docs/threat-model.md, docs/architecture and the runbook for changed secrets match
<!-- AC:END -->
