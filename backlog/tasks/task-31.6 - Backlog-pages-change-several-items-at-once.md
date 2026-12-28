---
id: TASK-31.6
title: 'Backlog pages: change several items at once'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-23T11:40:35Z'
updated_date: '2026-12-28T09:08:09Z'
field_updated_at:
  status: '2026-12-28T09:08:09.719Z'
  assignee: '2026-12-28T08:51:30.967Z'
  content: '2026-12-28T09:08:09.719Z'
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
  - at: '2026-12-28T09:08:09Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Setting a milestone or a label on many items means opening each one. EditItems already changes up to 100 items, or none of them.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 In the list, a person selects items and sets the milestone, priority or labels of all of them together
- [x] #2 Before it is saved, the page says how many items change and how
- [x] #3 If somebody was faster on one of them, nothing is saved, and the page names that item and keeps the selection
- [x] #4 Everything works with the keyboard and a screen reader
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-28: EditItems does change up to 100 items or none, and names the item in a conflict. It refused to remove a label from several items when one of them did not have it; now it skips those, and refuses a label that none of them has. One item is as strict as before.

Seen in a browser against the local stack, whose api was still that of main: three items selected, changed and saved with only the keyboard. Another write in between was named with its item, person and field, nothing was saved, and the selection stayed. The bar never covered what had the focus. At 390 px the form fits too. The tree that a screen reader gets has the names of all fields; no real screen reader was used.

Removing a label that only some of the items have was tested against Postgres (TestAPI), not in the browser.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
In the list, a person ticks items and sets the milestone, priority or labels of all of them in one write (web/src/bulk.tsx). The form says before how many items change and what each choice replaces. If somebody was faster, nothing is saved, and the page names the item, the person and the fields, and keeps the selection. More than 100 are not saved; one button keeps the first 100. EditItems now removes a label from those of several items that have it. make check passed on 892eeaa, with web-test, backlog-test and dev-e2e; the keyboard flow was also seen in a browser. Not tried with a real screen reader.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-28T08:58:31Z by @claude

> What does the page do when more than 100 items are selected?

Answered 2026-12-28T08:58:34Z by @claude

> It saves nothing, says why, and offers to keep the first 100. Splitting into several writes would not be all or nothing: if somebody was faster in the second part, the first would be saved already.

### Q2

Asked 2026-12-28T08:58:37Z by @claude

> Send only the items that change, or all that are selected?

Answered 2026-12-28T08:58:39Z by @claude

> All that are selected. An item that already is as wanted can have been changed by somebody else in the meantime, and criterion 3 is about each of them. Its version goes up although nothing in it changes, as with every edit.
<!-- SECTION:QUESTIONS:END -->
