---
id: TASK-29.2
title: 'Backlog: API and command line on par with Backlog.md'
status: To Do
assignee: []
created_date: '2026-12-22T20:42:38Z'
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
ordinal: 75000
workflow_history:
  - at: '2026-12-22T20:42:39Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
People and assistants work with the backlog all day, so it has to be as quick as Backlog.md, which they know. The table in ADR-0038 lists its functions. An assistant uses a backlog well only when the tool explains how, which is why the instructions are part of this.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The command line creates, views, edits, links, searches, filters, takes, asks, answers, comments, archives and restores items
- [ ] #2 It shows what is ready, what is blocked and by what, and the steps by dependency
- [ ] #3 Every command that reads has JSON output with a version
- [ ] #4 A command prints instructions for assistants: how to find, create, do and finish work
- [ ] #5 The roles of ADR-0019 hold as in the table of ADR-0038, shown in a test for each row
- [ ] #6 tada item, start and run work as before
<!-- AC:END -->
