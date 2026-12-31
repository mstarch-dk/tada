---
id: TASK-67
title: Development environment (epic)
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-31T07:47:06Z'
updated_date: '2026-12-31T09:40:09Z'
field_updated_at:
  content: '2026-12-31T07:47:36.360Z'
  status: '2026-12-31T09:40:09.736Z'
  assignee: '2026-12-31T09:40:09.736Z'
labels:
  - epic
dependencies: []
priority: medium
type: task
ordinal: 182000
workflow_history:
  - at: '2026-12-31T07:47:07Z'
    status: To Do
  - at: '2026-12-31T09:40:09Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The development machine runs the compose stack, a kind cluster and the test suites of several sessions at the same time. Faults and waste in this environment cost time and hide real faults, and so far each was a task on its own, without a common place. This epic collects the work that keeps the environment healthy, fast and easy to understand. Related tasks that started before it and stay on their own: TASK-52 [Faster local checks], TASK-54 [Idle load of the local stacks], TASK-55 [Test on kind less often] and TASK-66 [Disk space of the development machine].
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Every sub-task is done, or the owner has decided to drop it
<!-- AC:END -->
