---
id: TASK-31.1
title: 'Backlog pages: suggestions while typing'
status: To Do
assignee: []
created_date: '2026-12-23T11:38:04Z'
labels:
  - backlog
  - ui
dependencies:
  - TASK-29.9
references:
  - docs/user-stories.md
  - web/README.md
parent_task_id: TASK-31
priority: low
type: enhancement
ordinal: 94000
workflow_history:
  - at: '2026-12-23T11:38:04Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The owner tried the pages of 29.9 [Pages with a map of the work] on 2026-12-23: for them to be really useful, a person must find items, labels and people by typing a part of the name, instead of knowing numbers by heart. They could also not find the button for a new item, which is only on the page of a repository.

The owner named "Part of", "Labels", "Waits for", "Assigned to" and "other things". Ask what the other things are before the work begins.

Today these are free text: in web/src/newitem.tsx and in FactsEditor and the links of web/src/item.tsx, and the label filter in web/src/backlog.tsx. ListItems already returns the number, title, state, labels and assignees of all items, so probably no new RPC is needed. ListPeople is only for admins, and that right should not be widened for suggestions.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Part of, Waits for and the other links find an item by a part of its number or title, and show number, title and state
- [ ] #2 Labels, Assigned to and the label filter suggest what the repository already uses, and the fields also accept a new value
- [ ] #3 A field with several values shows each of them, and each can be removed on its own
- [ ] #4 The overview has a way to a new item for each repository, for people who may change the backlog
- [ ] #5 Everything works with the keyboard and a screen reader
- [ ] #6 Suggestions show text of agents and people only as text, shown by the test with hostile text
<!-- AC:END -->
