---
id: TASK-31.4
title: 'Backlog pages: add a blocker or a follow-up from an item'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-23T11:40:35Z'
updated_date: '2026-12-26T10:51:32Z'
field_updated_at:
  status: '2026-12-26T10:51:32.073Z'
  assignee: '2026-12-26T09:51:48.471Z'
  content: '2026-12-26T10:42:56.032Z'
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
ordinal: 97000
workflow_history:
  - at: '2026-12-23T11:40:35Z'
    status: To Do
  - at: '2026-12-26T09:51:48Z'
    from: To Do
    status: In Progress
  - at: '2026-12-26T10:42:56Z'
    checked: {ac: [1, 2, 3]}
  - at: '2026-12-26T10:51:32Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Today a person first creates an item, and then links it by its number. During work, a blocker or a follow-up turns up while the item is open.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 From the page of an item, a person creates an item that this one waits for, or one that was discovered from it, in one step
- [x] #2 If the item is created and the link is refused, the page says so and offers to try the link again
- [x] #3 A circle of dependencies is refused with an explanation
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Together with TASK-31.2, in one pull request, with the same form.
1. "Add blocker" and "Add follow-up" stand next to "Add sub-task" at the top of the page of an item. A blocker only for an open item.
2. A follow-up is created with its link in one transaction (discovered_from in CreateItem), so it is there with the link or not at all.
3. A blocker needs two writes, because the link belongs to the item that waits: CreateItem, then EditItems on the first item with the version that the form has loaded.
4. If the second write is refused, the page of the new item opens and says that the item exists, that the link does not, and why, with "Try the link again". That only sends the second write, with the version of the item as it is then. The page looks at the links of the new item to know whether the link is there, so it is right after a reload too.
5. A circle can come from "Waits for" in the form. The database refuses it; the page explains it and says which link to remove, which is on the same page.
6. Tests in backlog.test.tsx, and one in internal/backlog for the follow-up and the circle against the database. No migration, no change of the API.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-26: built, in draft pull request 146. Seen in a browser, wide and at 390 px and with the keyboard, but with a made-up server behind the built pages: Docker Desktop had taken over the Docker socket. Still to do once Docker is decided: the same against the real local stack, web-test after the last change of a sentence, and make check.

2026-12-26, seen on the local stack in a browser (the database was at migration 47 of another branch), and in the tests of backlog.test.tsx:
#1 A blocker and a follow-up from the page of an item, each with one form. The links were there afterwards.
#2 The item was changed by another write while the form was open: the page said that the new item exists, that the link does not, and why. Trying again added the link, and there was no second item.
#3 A blocker that itself waits for something that waits for the first item: refused by the database, with the explanation on the page, also after a reload. After removing the link on the same page, trying again worked.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Add blocker and Add follow-up stand at the top of an item. A follow-up is created with its link in one transaction, a blocker in two writes, for the reasons in question 1. If the link is refused, the page of the new item says why and offers to try only the link again. Only the pages changed. make check passed on 5b369f5.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-26T09:51:48Z by @claude

> Create the blocker and its link in one transaction on the server, or in two writes from the page?

Answered 2026-12-26T09:51:49Z by @claude

> Two writes, with the API as it is. One transaction would need a new field of CreateItem that changes another item, which every other write only does with the version that the caller has read. It would also throw away the whole new item when only the link is refused, and criterion 2 wants the item kept and the link tried again. For a sub-task and a follow-up the link belongs to the new item, so there it is one transaction already, and nothing half can be left.
<!-- SECTION:QUESTIONS:END -->
