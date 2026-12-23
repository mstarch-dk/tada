---
id: TASK-31.6
title: 'Backlog pages: change several items at once'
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
ordinal: 99000
workflow_history:
  - at: '2026-12-23T11:40:35Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Setting a milestone or a label on many items means opening each one. EditItems already changes up to 100 items, or none of them.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 In the list, a person selects items and sets the milestone, priority or labels of all of them together
- [ ] #2 Before it is saved, the page says how many items change and how
- [ ] #3 If somebody was faster on one of them, nothing is saved, and the page names that item and keeps the selection
- [ ] #4 Everything works with the keyboard and a screen reader
<!-- AC:END -->
