---
id: TASK-29
title: Shared backlog for people, their assistants and tada (epic)
status: To Do
assignee: []
created_date: '2026-12-22T20:42:38Z'
labels:
  - backlog
  - epic
dependencies: []
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
priority: high
type: feature
ordinal: 73000
workflow_history:
  - at: '2026-12-22T20:42:38Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
tada itself is steered with Backlog.md: epics, dependencies, priorities, criteria and notes. It offers its users nothing like that: a work item has a title, a text and a state, an agent sees only its own item, and a developer who works on the same product without tada has no common list with it. ADR-0038, accepted by the owner on 2026-12-22, decides the model, the rights and the order of work. Tasks 29.1 to 29.4 are useful for manual work alone and need no agent and no money for models.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The whole backlog of tada is imported from Backlog.md, and the trial run names no loss
- [ ] #2 Exported again and read by Backlog.md, it gives the same JSON, except for differences that are listed and that the owner accepted
- [ ] #3 Every function in the table of ADR-0038 without a No is shown by a test
- [ ] #4 An assistant did one real task of tada from start to end with only the new backlog: find, take, plan, ask, tick criteria, sum up
- [ ] #5 No imported item can start before a person releases it
<!-- AC:END -->
