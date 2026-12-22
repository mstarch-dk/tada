---
id: TASK-29.9
title: 'Backlog: pages with a map of the work'
status: To Do
assignee: []
created_date: '2026-12-22T20:42:42Z'
labels:
  - backlog
  - ui
dependencies:
  - TASK-29.2
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
parent_task_id: TASK-29
priority: medium
type: feature
ordinal: 82000
workflow_history:
  - at: '2026-12-22T20:42:43Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The pages show lists of runs and items, so nobody sees where a goal stands or what waits for them. For tada itself the skill summarize-backlog draws such a map; a user of tada has nothing.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A map shows epics, items and dependencies, with what works, what waits for a person, and what is blocked and by what
- [ ] #2 A page of an item shows all its fields, history, runs, pull requests and cost, also for work of people
- [ ] #3 A person creates, edits, orders, links and declines items there
- [ ] #4 Text of agents and people is shown only as text
<!-- AC:END -->
