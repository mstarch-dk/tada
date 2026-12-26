---
id: TASK-31.1
title: 'Backlog pages: suggestions while typing'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-23T11:38:04Z'
updated_date: '2026-12-26T15:45:33Z'
field_updated_at:
  status: '2026-12-26T15:45:28.339Z'
  assignee: '2026-12-26T15:45:28.339Z'
  content: '2026-12-26T15:45:33.243Z'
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
  - at: '2026-12-26T15:45:28Z'
    from: To Do
    status: In Progress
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

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. web/src/suggest.tsx: a text field with a list below it (the combobox pattern of ARIA), and on top of it Several, a field whose chosen values stand above it and are removed one by one. Several knows three kinds: any text (labels, people), an item, and only what exists (milestone). 31.6 can use it again. No npm package.
2. The names come from one ListItems of the repository: numbers with title and state, labels, assignees, and the logins of those who took something. It loads when a person goes into such a field, on the form of a new item at once. If it fails, the fields still take what is typed.
3. New item: Part of, Waits for, Labels, Assigned to, Milestone. Page of an item: the links, and Labels, Assigned to and Milestone under Facts. List: the filters Label, Assigned to, Taken by and Milestone (also on the map), and the search, which opens the chosen item.
4. A text that is still in a field when the form is sent counts as well. Nothing typed is lost, and api says what it does not know.
5. The overview gets "New item" for each repository, for people who may change the backlog.
6. No change of the API, no wider right for ListPeople. Tests with the keyboard, roles and hostile text; the guide and web/README.md; a look in the browser, also at 390 px.
<!-- SECTION:PLAN:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-26T15:45:30Z by @claude

> What are the "other things" that should suggest something while typing?

Answered 2026-12-26T15:45:31Z

> The owner, 2026-12-26: also the filters "Assigned to" and "Taken by", the milestone, and the search in the list, which suggests items by number or title and opens the chosen one. Not the documentation, decisions, references and changed files, and no search for similar items while the title is typed.
<!-- SECTION:QUESTIONS:END -->
