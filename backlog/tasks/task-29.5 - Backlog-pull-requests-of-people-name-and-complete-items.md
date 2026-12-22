---
id: TASK-29.5
title: 'Backlog: pull requests of people name and complete items'
status: To Do
assignee: []
created_date: '2026-12-22T20:42:40Z'
labels:
  - backlog
  - promotion
dependencies:
  - TASK-29.1
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
parent_task_id: TASK-29
priority: medium
type: feature
ordinal: 78000
workflow_history:
  - at: '2026-12-22T20:42:40Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Work without tada is invisible to it today. When a merge completes an item, whatever waited for it can begin, and the backlog stays right without anybody maintaining it. integrations already reads merged pull requests with fixed patterns (ADR-0018).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The lines Item and Completes with a number are found in merged pull requests, and only from authors with write access
- [ ] #2 Completes makes the item done and is in its history; a second look changes nothing
- [ ] #3 Branches, commits and pull requests of tada carry the number of the item
- [ ] #4 No other text of a pull request is stored or reaches an agent
<!-- AC:END -->
