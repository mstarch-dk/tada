---
id: TASK-31.2
title: 'Backlog pages: add a sub-task from its parent'
status: To Do
assignee: []
created_date: '2026-12-23T11:40:34Z'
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
ordinal: 95000
workflow_history:
  - at: '2026-12-23T11:40:34Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The button exists as "New item inside this one", but under "Links to other items" on the page of an item, where the owner did not find it. A sub-task should be one click from its parent, without typing a number.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The page of an item has "Add sub-task" at the top, and the map has it on each epic, for people who may change the backlog
- [ ] #2 The new item is linked to its parent, and the form suggests the milestone and labels of the parent, which the person can change
- [ ] #3 After creating it, the person can go back to the parent
<!-- AC:END -->
