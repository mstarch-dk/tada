---
id: TASK-31.6
title: 'Backlog pages: change several items at once'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-23T11:40:35Z'
updated_date: '2026-12-28T08:54:12Z'
field_updated_at:
  status: '2026-12-28T08:51:30.967Z'
  assignee: '2026-12-28T08:51:30.967Z'
  content: '2026-12-28T08:54:12.526Z'
labels:
  - backlog
  - ui
dependencies:
  - TASK-29.9
references:
  - web/README.md
modified_files:
  - internal/backlog/edit.go
  - internal/backlog/api_test.go
  - proto/tada/v1/backlog.proto
  - web/src/bulk.tsx
  - web/src/backlog.tsx
  - web/src/edit.tsx
  - web/src/styles.css
  - web/src/backlog.test.tsx
  - docs/guide/backlog.md
  - web/README.md
parent_task_id: TASK-31
priority: low
type: enhancement
ordinal: 99000
workflow_history:
  - at: '2026-12-23T11:40:35Z'
    status: To Do
  - at: '2026-12-28T08:51:30Z'
    from: To Do
    status: In Progress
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

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. The list gets a checkbox for each item and one for all, only for people who may change the backlog. A bar that stays in view says how many are selected and opens the form.
2. New web/src/bulk.tsx: a form above the list with milestone, priority, labels to add and labels to remove. Each begins with "Leave as it is".
3. Below the fields the page says how many of the selected items change, and for each field what it replaces and in how many items. The button names the number too.
4. All selected items go to EditItems with the version on the page, also those that already are as wanted, so that somebody who was faster on any of them stops the write.
5. When somebody was faster, the page compares the versions and says which items changed, by whom and in which fields. Selection and form stay. The newer list is loaded only when the person asks for it.
6. More than 100 selected: nothing can be saved, the page says why, and one button keeps the first 100. No splitting into several writes, because then it would no longer be all or nothing.
7. Server: EditItems refuses to remove a label from several items when one of them does not have it. With several items it skips those, and refuses only a label that none of them has. No new field, no migration.
8. Tests in backlog.test.tsx and internal/backlog, docs/guide/backlog.md and web/README.md, and a look in a browser with the keyboard.
<!-- SECTION:PLAN:END -->
