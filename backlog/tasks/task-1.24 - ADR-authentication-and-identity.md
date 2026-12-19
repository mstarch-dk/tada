---
id: TASK-1.24
title: 'ADR: authentication and identity'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-19T20:11:00Z'
labels:
  - adr
  - security
milestone: m-0
dependencies:
  - TASK-1.2
parent_task_id: TASK-1
priority: medium
type: docs
ordinal: 25000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The plan drops Keycloak for the MVP in favour of Dex or Forgejo OIDC to limit operational load; the choice affects the API, the UI, RBAC and local dev auth.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Dex, Forgejo OIDC and Keycloak are compared on operational burden, features needed (roles, groups), local-dev story and migration path
- [x] #2 The decision includes a dev-auth mode for local runs and how it is prevented from running in staging or prod
- [x] #3 An outline of run-scoped service tokens for sandboxes is included (issuer, lifetime, scopes)
- [x] #4 Status is Accepted with the owner as decider
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Compare Dex, Forgejo and Keycloak from documentation, and try Forgejo's login and tokens in a throwaway container. 2. Draft the ADR as Proposed. 3. Owner decides. 4. On acceptance: notes in plan v3 (1, 14) and ADR-0012, threat model O6 and T14, services.md and agent-run.md, tasks for phase 1.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-19: ADR-0019 is drafted with status Proposed: Dex with GitHub for people, roles in tada, signed tokens and a Forgejo user per run. Tried on Forgejo 15.0.14: an application that logs a person in gets all their rights, also as administrator, whatever scope it asks for. Dex and Keycloak were not run. Waiting for the owner's decision.

2026-12-19: the owner accepted ADR-0019.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
ADR-0019 is accepted by the owner: people log in with GitHub through Dex, tada keeps the roles, and each run gets signed tokens per service and its own Forgejo user. Development login is not compiled into releases. Forgejo as login was rejected after a test showed that it gives applications all rights of the person. Dex and Keycloak were judged from documentation only. Plan v3, ADR-0012, the threat model (T14, T27, O6) and the architecture documents follow; TASK-9 and TASK-10 build it. Nothing is built yet.
<!-- SECTION:FINAL_SUMMARY:END -->
