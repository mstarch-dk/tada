---
id: TASK-29.10
title: 'Backlog: planner that turns a specification into drafts'
status: To Do
assignee: []
created_date: '2026-12-22T20:42:43Z'
labels:
  - backlog
  - intake
dependencies:
  - TASK-29.7
  - TASK-29.8
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
parent_task_id: TASK-29
priority: low
type: feature
ordinal: 83000
workflow_history:
  - at: '2026-12-22T20:42:43Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A larger solution has to be cut into items before tada can build it, and the plan names a planner without a task for it. With the backlog it only has to write drafts. Before it is started, check whether an assistant with 29.4 [MCP for assistants] already does this well enough.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 From a specification, the planner drafts an epic with items, criteria and dependencies, each within the size limit of ADR-0006
- [ ] #2 Each part of the specification leads to an item or is listed as not covered
- [ ] #3 Refused types of ADR-0006 are drafted as work for a person, at the right place in the order
- [ ] #4 Nothing is released by the planner
- [ ] #5 It runs with the fake model on compose
<!-- AC:END -->
