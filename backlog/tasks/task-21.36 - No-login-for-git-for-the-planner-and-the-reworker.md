---
id: TASK-21.36
title: No login for git for the planner and the reworker
status: To Do
assignee: []
created_date: '2026-12-28T16:58:04Z'
labels: []
dependencies:
  - TASK-21.24
references:
  - docs/threat-model.md
  - internal/bugfix/activities.go
parent_task_id: TASK-21
priority: low
type: enhancement
ordinal: 154000
workflow_history:
  - at: '2026-12-28T16:58:06Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Found in TASK-21.24: planner and reworker get the same login for git as an implementer, so they can push to the branch of their own run. Nothing reads that branch, and tada takes no change from them. agent-runner needs a login only to fetch the code. The owner agreed to this task on 2026-12-28.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A planner and a reworker still get the code of their repository
- [ ] #2 A push with what they get is refused, also to the branch of their own run, and a test on a real Forgejo shows it
- [ ] #3 The rows of planner and reworker in the threat model say so
<!-- AC:END -->
