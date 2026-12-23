---
id: TASK-31.4
title: 'Backlog pages: add a blocker or a follow-up from an item'
status: To Do
assignee: []
created_date: '2026-12-23T11:40:35Z'
labels:
  - backlog
  - ui
dependencies:
  - TASK-29.9
references:
  - web/README.md
parent_task_id: TASK-31
priority: low
type: enhancement
ordinal: 97000
workflow_history:
  - at: '2026-12-23T11:40:35Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Today a person first creates an item, and then links it by its number. During work, a blocker or a follow-up turns up while the item is open.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 From the page of an item, a person creates an item that this one waits for, or one that was discovered from it, in one step
- [ ] #2 If the item is created and the link is refused, the page says so and offers to try the link again
- [ ] #3 A circle of dependencies is refused with an explanation
<!-- AC:END -->
