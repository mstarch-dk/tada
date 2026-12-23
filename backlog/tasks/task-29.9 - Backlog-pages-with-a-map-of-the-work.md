---
id: TASK-29.9
title: 'Backlog: pages with a map of the work'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T20:42:42Z'
updated_date: '2026-12-23T10:27:36Z'
field_updated_at:
  status: '2026-12-23T10:27:36.079Z'
  assignee: '2026-12-23T10:27:36.079Z'
  content: '2026-12-23T10:27:36.079Z'
labels:
  - backlog
  - ui
dependencies:
  - TASK-29.2
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
parent_task_id: TASK-29
priority: medium
type: feature
ordinal: 82000
workflow_history:
  - at: '2026-12-22T20:42:43Z'
    status: To Do
  - at: '2026-12-23T10:27:36Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The pages show lists of runs and items, so nobody sees where a goal stands or what waits for them. For tada itself the skill summarize-backlog draws such a map; a user of tada has nothing.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A map shows epics, items and dependencies, with what works, what waits for a person, and what is blocked and by what
- [ ] #2 A page of an item shows all its fields, history, runs, pull requests and cost, also for work of people
- [ ] #3 A person creates, edits, orders, links and declines items there
- [ ] #4 Text of agents and people is shown only as text
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. API, only where a page lacks something: GetItem also returns the runs, pull requests and cost of an item (tada's and those of people); ListItems also names the finished blockers, so that the map can show the whole graph; ListWorkItems also returns the number of an item and the repositories to choose from. No new RPC, because the table of rights in internal/auth belongs to TASK-29.4 at the moment.
2. Pages: /backlog (repositories), /backlog/<owner>/<name> (map), ?view=list (order and filters), /new, and /<number> (item).
3. Map: one band per epic with its progress; each open item in one of the groups in progress, waits for a person, blocked, can begin. Arrows inside an epic, and by what it is blocked as text on every card. Above it, what waits for a person with the reason, and which items hold back the most. Finished items on demand.
4. Item page: all fields, relations, requests (read only), history, runs, pull requests and cost. Edit in place, for operators; every write names the version of the page. A refused write says who changed what, and keeps the text that was typed.
5. Tests: hostile text on every new page, refused writes, rights, layout and order as functions; the API on a real Postgres.
6. Look at it in a browser with the backlog of tada itself, imported into a throwaway Postgres, so that the shared stack is not touched.
7. Docs: web/README, internal/backlog, user stories, services.md. Then main, make check, pull request.
<!-- SECTION:PLAN:END -->
