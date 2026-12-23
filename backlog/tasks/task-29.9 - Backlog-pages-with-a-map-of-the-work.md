---
id: TASK-29.9
title: 'Backlog: pages with a map of the work'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T20:42:42Z'
updated_date: '2026-12-23T10:51:25Z'
field_updated_at:
  status: '2026-12-23T10:51:25.853Z'
  assignee: '2026-12-23T10:27:36.079Z'
  content: '2026-12-23T10:51:25.853Z'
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
  - at: '2026-12-23T10:51:25Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The pages show lists of runs and items, so nobody sees where a goal stands or what waits for them. For tada itself the skill summarize-backlog draws such a map; a user of tada has nothing.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A map shows epics, items and dependencies, with what works, what waits for a person, and what is blocked and by what
- [x] #2 A page of an item shows all its fields, history, runs, pull requests and cost, also for work of people
- [x] #3 A person creates, edits, orders, links and declines items there
- [x] #4 Text of agents and people is shown only as text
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Evidence on commit 388404f:
- #1: web/src/plan.test.ts and backlog.test.tsx (map: epics, items, arrows, five groups, reasons, requests). Seen in a browser with the 119 items of tada itself, in less than 0.4 s.
- #2: backlog.test.tsx (every field), TestWorkOfItem on a real Postgres (runs, pull requests and cost, also for an item that only people worked on).
- #3: backlog.test.tsx (each write names the version and only what changed; roles) and by hand in a browser with two people on one item, who created, edited, ordered, linked, took and declined.
- #4: backlog.test.tsx with hostile text in every field of the map, list and item, also while editing and in a refusal; seen in a browser with the content security policy.
make check passed: backlog-test, overview-test, dev-e2e.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
People see the backlog of a repository as a map and as an ordered list, open an item with everything about it, and create, edit, order, link, take and decline items there. A write that came too late says who changed what, and keeps the text.

Decided here:
- No new RPC, because every one needs a line in internal/auth, which belonged to TASK-29.4 at the time. GetItem returns the work of an item, ListItems the finished blockers, and ListWorkItems the repositories.
- An arrow is drawn only inside an epic, and only if it does not follow from others. What an item waits for elsewhere is text on its card.
- An address in a text is never a link, also not that of a pull request.
- An epic without open items is shown as waiting for a person: is the goal reached?

For 29.6: requests are listed on the map and on the page of an item, without a way to answer. The buttons for the state of an item are in State in web/src/item.tsx. Milestones can be chosen but not made on a page, and deleting an item stays on the command line.
<!-- SECTION:FINAL_SUMMARY:END -->
