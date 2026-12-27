---
id: TASK-42
title: >-
  Services have their own database roles, and connections between them are
  encrypted
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-26T11:02:28Z'
updated_date: '2026-12-27T13:58:45Z'
field_updated_at:
  status: '2026-12-27T13:51:49.338Z'
  assignee: '2026-12-27T13:51:49.338Z'
  content: '2026-12-27T13:58:45.921Z'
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
  - at: '2026-12-27T13:51:49Z'
    from: To Do
    status: In Progress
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

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Find out from the code which queries each service can reach (db/queries/services.json, kept equal to the code by a unit test), and from those which rights it needs. Services with a connection: api, orchestrator-worker, model-gateway, mcp-gateway, backlog-tools, integrations; audit-copier has tada_audit already.
2. A role for each service: tada_<service>, made by roles.sh; one without a password cannot log in. A migration gives each role its rights: by table for reading, adding and deleting, by column for changing. Nobody gets rights on a new table by default. tada_service loses its rights and its login; only local tests and branches from before keep it, as a member of all the others.
3. Tests on a throwaway Postgres: every query of a service works with its role, every right is needed by one of them, and each role is refused what it must not do. The append-only tables stay append-only for all.
4. Use the roles in compose, the charts, kind and the pilot (secrets.sh, new-secrets.sh, its rehearsal). A new password for each in the runbooks for updating and for changed secrets. Nothing is deployed.
5. ADR, Proposed: which connections are encrypted, for the pilot and a cluster, and whether Temporal gets an authoriser. The owner decides before anything of it is built.
6. Threat model, architecture, environments, runbooks. make check once on the final combination, draft pull request ready for review.
<!-- SECTION:PLAN:END -->
