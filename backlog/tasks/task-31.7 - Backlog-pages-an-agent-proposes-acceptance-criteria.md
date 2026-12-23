---
id: TASK-31.7
title: 'Backlog pages: an agent proposes acceptance criteria'
status: To Do
assignee: []
created_date: '2026-12-23T11:40:35Z'
updated_date: '2026-12-23T20:38:55Z'
field_updated_at:
  content: '2026-12-23T20:38:55.380Z'
labels:
  - backlog
  - ui
dependencies:
  - TASK-29.9
references:
  - web/README.md
  - docs/user-stories.md
parent_task_id: TASK-31
priority: low
type: enhancement
ordinal: 100000
workflow_history:
  - at: '2026-12-23T11:40:36Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Good criteria are the hardest part of an item, and tada checks its work against them. From a title and a description, an agent should propose criteria that the person takes over, changes or drops. Asked for by the owner on 2026-12-23.

It is smaller than 29.10 [Backlog planner], which cuts a specification into items: this helps with one item, while the person writes it. Decide first whether they share a prompt and an agent. An assistant with MCP can already do it outside the pages.

To decide before the work begins: whether the agent also reads the code of the repository, or only the texts and the parent (better proposals, against more time, cost and a sandbox); which budget pays, because there is no run yet; and which service asks the model, because api has no way to model-gateway today. A new connection needs the architecture diagrams and the threat model.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 While creating or editing an item, a person asks for proposals, and gets them from the title, the description and the parent
- [ ] #2 Nothing is saved by the agent: the person takes over, changes or drops each proposal, and existing criteria are never replaced
- [ ] #3 Each proposal says how somebody sees that it is met, and the agent asks a question if the description is too vague for that
- [ ] #4 The cost is within a budget and is shown, and nothing is asked of a model without a click
- [ ] #5 Hostile text in an item can at most lead to a bad proposal, which is shown only as text
- [ ] #6 It runs with the fake model on compose
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: 21.14 has no analyst agent any more, so proposing criteria for one item is only here.
<!-- SECTION:NOTES:END -->
