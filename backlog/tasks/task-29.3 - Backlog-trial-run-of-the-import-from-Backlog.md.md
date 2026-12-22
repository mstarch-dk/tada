---
id: TASK-29.3
title: 'Backlog: trial run of the import from Backlog.md'
status: To Do
assignee: []
created_date: '2026-12-22T20:42:39Z'
labels:
  - backlog
  - cli
dependencies:
  - TASK-29.1
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
parent_task_id: TASK-29
priority: high
type: feature
ordinal: 76000
workflow_history:
  - at: '2026-12-22T20:42:39Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The backlog of tada is the test of the model: 104 tasks with dependencies, history and long notes. A trial run early shows what the model lacks while it is still cheap to change.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A command reads a project through the JSON of Backlog.md, writes nothing, and names every value that has no place
- [ ] #2 An unknown version or field of the JSON stops it with a clear message
- [ ] #3 A run on the backlog of tada names no loss, or each loss has a task or a decision of the owner
- [ ] #4 A small fixture project with every field is imported into a throwaway database, and numbers, relations, texts, dates and history are compared
<!-- AC:END -->
