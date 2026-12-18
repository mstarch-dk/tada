---
id: TASK-1.24
title: 'ADR: authentication and identity'
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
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
- [ ] #1 Dex, Forgejo OIDC and Keycloak are compared on operational burden, features needed (roles, groups), local-dev story and migration path
- [ ] #2 The decision includes a dev-auth mode for local runs and how it is prevented from running in staging or prod
- [ ] #3 An outline of run-scoped service tokens for sandboxes is included (issuer, lifetime, scopes)
- [ ] #4 Status is Accepted with the owner as decider
<!-- AC:END -->
