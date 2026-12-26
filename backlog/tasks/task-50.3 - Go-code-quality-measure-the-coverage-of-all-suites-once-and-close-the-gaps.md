---
id: TASK-50.3
title: 'Go code quality: measure the coverage of all suites once, and close the gaps'
status: To Do
assignee: []
created_date: '2026-12-26T17:52:37Z'
labels:
  - go
dependencies:
  - TASK-50.2
parent_task_id: TASK-50
priority: medium
type: task
ordinal: 139000
workflow_history:
  - at: '2026-12-26T17:52:38Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
make test skips the suites with a database or Forgejo, so the coverage that it shows for backlog, promotion, runcreds and runcontrol is far too low and nobody knows the real one. There is no percentage as a gate.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The coverage per package over the unit tests and the suites on throwaway containers is known and noted here
- [ ] #2 Uncovered error paths in auth, runcreds, promotion, runcontrol and sandbox that matter have a test
<!-- AC:END -->
