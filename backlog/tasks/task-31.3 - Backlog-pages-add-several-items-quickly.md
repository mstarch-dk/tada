---
id: TASK-31.3
title: 'Backlog pages: add several items quickly'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-23T11:40:34Z'
updated_date: '2026-12-26T15:27:18Z'
field_updated_at:
  status: '2026-12-26T15:27:18.169Z'
  assignee: '2026-12-26T15:27:18.169Z'
  content: '2026-12-26T15:27:18.170Z'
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
ordinal: 96000
workflow_history:
  - at: '2026-12-23T11:40:35Z'
    status: To Do
  - at: '2026-12-26T15:27:18Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
To split an epic, each item needs the full form today. A person should be able to write only titles, one after the other, and fill in the rest later.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Under an epic or an item, a title and Enter create an item with this parent, and the next title can be typed at once
- [ ] #2 An item that could not be created keeps its title in the field and says why
- [ ] #3 It is a draft or ready, as the person chooses for all of them
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. "Add several sub-tasks" stands at the top of the page of an item, next to "Add sub-task", for people who may change the backlog. It opens a part of the page directly below, with the cursor in the field for the title.
2. Enter sends the title and empties the field at once, so that nobody waits for the server. The items are created one after the other, so their numbers follow the order in which they were typed.
3. What was created is listed with a link. A refused title stays in a field of its own with the reason, to be changed and sent again or removed: the next title may already be half typed, and must not be overwritten.
4. Ready or draft is chosen once, above the titles. Ready is the default, as in the form of a new item. The items get the milestone and the labels of the parent, as with "Add sub-task", and the page says so.
5. New file web/src/quickadd.tsx; what a sub-task takes over from its parent moves into one function that both ways use. No change of the API.
6. Tests with a refusal, a slow server and hostile text, the guide, web/README.md, a look in the browser with the keyboard and at 390 px.
<!-- SECTION:PLAN:END -->
