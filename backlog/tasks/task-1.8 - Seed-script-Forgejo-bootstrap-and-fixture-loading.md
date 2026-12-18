---
id: TASK-1.8
title: 'Seed script: Forgejo bootstrap and fixture loading'
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - env
  - compose
milestone: m-0
dependencies:
  - TASK-1.7
  - TASK-1.6
parent_task_id: TASK-1
priority: high
type: feature
ordinal: 9000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A fresh Forgejo has no users, tokens, repos or webhooks. A repeatable seed turns an empty stack into the starting state every end-to-end test assumes, and makes dev-reset cheap.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 make dev-seed is idempotent: running it twice produces no errors and no duplicate resources
- [ ] #2 It creates admin and service users, organisations and API tokens on both Forgejo instances and writes tokens to a gitignored file
- [ ] #3 Fixtures are loaded into staging as working repos and into the github-standin as product repos with branch protection on main
- [ ] #4 Webhooks from both instances to a placeholder receiver URL are configured
- [ ] #5 After make dev-reset, make dev-up and make dev-seed the observable state matches the first run, verified by an API check script
<!-- AC:END -->
