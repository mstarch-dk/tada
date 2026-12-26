---
id: TASK-31.2
title: 'Backlog pages: add a sub-task from its parent'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-23T11:40:34Z'
updated_date: '2026-12-26T10:51:31Z'
field_updated_at:
  status: '2026-12-26T10:51:31.030Z'
  assignee: '2026-12-26T09:51:47.911Z'
  content: '2026-12-26T10:42:55.513Z'
labels:
  - backlog
  - ui
dependencies:
  - TASK-29.9
references:
  - web/README.md
modified_files:
  - web/src/newitem.tsx
  - web/src/item.tsx
  - web/src/map.tsx
  - web/src/backlog.tsx
  - web/src/App.tsx
  - web/src/ui.tsx
  - web/src/backlog.test.tsx
  - web/src/styles.css
  - docs/guide/backlog.md
  - web/README.md
parent_task_id: TASK-31
priority: low
type: enhancement
ordinal: 95000
workflow_history:
  - at: '2026-12-23T11:40:34Z'
    status: To Do
  - at: '2026-12-26T09:51:47Z'
    from: To Do
    status: In Progress
  - at: '2026-12-26T10:42:55Z'
    checked: {ac: [1, 2, 3]}
  - at: '2026-12-26T10:51:31Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The button exists as "New item inside this one", but under "Links to other items" on the page of an item, where the owner did not find it. A sub-task should be one click from its parent, without typing a number.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The page of an item has "Add sub-task" at the top, and the map has it on each epic, for people who may change the backlog
- [x] #2 The new item is linked to its parent, and the form suggests the milestone and labels of the parent, which the person can change
- [x] #3 After creating it, the person can go back to the parent
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Together with TASK-31.4, in one pull request: one form (newitem.tsx) that knows from which item it was opened, and how the new item is linked to it.
1. The form gets ?parent=, ?blocks= or ?from= with the number of the item. It loads that item, says in the title what the new item will be, and Cancel goes back to it.
2. For a sub-task it suggests the milestone (if it is not archived) and the labels of the parent. Not the label plan: it marks the epic of a plan, and brings the link to the page of the plan.
3. "Add sub-task" stands at the top of the page of an item and in the title of each epic on the map, only for people who may change the backlog. "New item inside this one" goes away.
4. After creating, the page of the new item says how it is linked, and has the way back to the parent.
5. Tests in backlog.test.tsx, the guide and web/README.md, a look in the browser.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-26: built, in draft pull request 146. Seen in a browser, wide and at 390 px and with the keyboard, but with a made-up server behind the built pages: Docker Desktop had taken over the Docker socket. Still to do once Docker is decided: the same against the real local stack, web-test after the last change of a sentence, and make check.

2026-12-26, seen on the local stack in a browser (the database was at migration 47 of another branch), and in the tests of backlog.test.tsx:
#1 The buttons at the top of an item and at the epic on the map. A viewer sees none of them, and api refuses their write with 403.
#2 From the map: the form had the milestone and the label of the epic, without its label plan. The new item is part of the epic. Changing the suggestions: in the test.
#3 Back to the epic from the page of the new item, and with Cancel.
The narrow screen (390 px) and the way with the keyboard were seen with a made-up server behind the same pages.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Add sub-task stands at the top of an item and at each epic on the map, and replaces New item inside this one. The form suggests the milestone and labels of the parent, and the page of the new item has the way back. Only the pages changed. make check passed on 5b369f5.
<!-- SECTION:FINAL_SUMMARY:END -->
