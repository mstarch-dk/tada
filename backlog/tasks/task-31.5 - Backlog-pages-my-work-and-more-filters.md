---
id: TASK-31.5
title: 'Backlog pages: my work and more filters'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-23T11:40:35Z'
updated_date: '2026-12-26T10:53:45Z'
field_updated_at:
  status: '2026-12-26T10:53:45.004Z'
  assignee: '2026-12-26T10:53:45.004Z'
  content: '2026-12-26T10:53:45.004Z'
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
ordinal: 98000
workflow_history:
  - at: '2026-12-23T11:40:35Z'
    status: To Do
  - at: '2026-12-26T10:53:45Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The list has search, label, milestone and state. A person also wants to see what is theirs. ListItems already filters by assignee, type, priority, ready and blocked, but not by who took an item.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The list filters by assigned to, taken by, type, priority, ready and blocked, and the address keeps the filters
- [ ] #2 "My work" shows in one click what the person has taken or is assigned to, also through their assistants
- [ ] #3 The page shows which filters are active, and removes them one by one or all at once
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. API: ListItemsRequest gets taken_by and only_mine. The rows already hold what is needed: an actor of kind assistant has the person_id of its person, so no migration. taken_by finds a person also through their assistants, and "tada". only_mine is "taken OR assigned" in one SQL condition, so the limit and the total stay right. Who "me" is comes from the session or the token, never from the request.
2. Assigned to and taken by ignore upper and lower case, as logins on GitHub do. An assignment by name, made before the person first logged in, counts as theirs. The priority medium also finds items without a priority, because the list shows and orders them as medium.
3. Command and assistants: --taken-by and --mine for tada item list and search; taken_by and only_mine for search_items. It is small.
4. Page: "My work" next to "Map" and "List and order"; search, state and milestone stay visible, the other filters are behind "More filters"; active filters stand above the list as buttons that remove them, with "Remove all". All of it is in the address. The rows also say who an item is assigned to.
5. Tests: filters on Postgres (make backlog-test), the page with vitest. Look at it in a browser, wide, narrow and with the keyboard only, with made-up answers.
6. docs/guide/backlog.md, docs/guide/commands.md, agent-instructions.md. Draft PR, one make check, ready.
Not part of it: suggestions while typing a name (31.1).
<!-- SECTION:PLAN:END -->
