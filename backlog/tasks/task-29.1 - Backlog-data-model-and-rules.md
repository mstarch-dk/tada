---
id: TASK-29.1
title: 'Backlog: data model and rules'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T20:42:38Z'
updated_date: '2026-12-22T21:30:32Z'
field_updated_at:
  content: '2026-12-22T21:30:32.366Z'
  status: '2026-12-22T21:30:32.366Z'
  assignee: '2026-12-22T21:30:32.366Z'
labels:
  - backlog
  - data
dependencies: []
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
parent_task_id: TASK-29
priority: high
type: feature
ordinal: 74000
workflow_history:
  - at: '2026-12-22T20:42:38Z'
    status: To Do
  - at: '2026-12-22T21:30:32Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
work_items has no number, parent, dependency, priority, criteria, notes or questions, so nothing can be planned with it. The rules belong in one package, because the API, MCP and later the tools for agents must all obey the same ones.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A migration adds the fields and relations of ADR-0038, and the work items and runs that exist stay valid
- [ ] #2 A circle in parent or blocked-by, a second use of a number, and a link to an item of another repository are refused by the database or the package
- [ ] #3 A write with an old version is refused, and two callers cannot take the same item, shown in a test with both at once
- [ ] #4 Every change of a field is in the history with who, when, before and after
- [ ] #5 Ready and blocked items, and the steps by dependency, are calculated and not stored
- [ ] #6 Items without a run are no longer deleted after 180 days; runs and transcripts keep their periods
- [ ] #7 The schema diagram shows the new tables
- [ ] #8 An item can be marked as for a person, and such an item cannot be released
- [ ] #9 Requests are stored apart from items with question, scope, answer and reason; an item can wait for several, and one request can hold several items
- [ ] #10 Only a person can answer a request, and withdrawing a yes holds back items that have not begun, shown in a test
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Migration 00021: extend work_items (number, type, parent, milestone, priority, rank, due date, labels, links, plan, notes, final summary, for a person, taken, release, version) and add tables for relations, criteria, questions, comments, assignees, milestones, requests, actors, numbers and history. Existing items get a number and a first history entry.
2. The database enforces what must hold whoever writes: numbers used once, same repository, no circles, version, history of every field (triggers, so that the run machinery is covered too), no release of an item for a person, no deletion past the function for it.
3. Package internal/backlog: actors (person, assistant, run, tada) with the table of ADR-0038, Create, Edit, Take, Release, requests, milestones, Get, List, Flow, Delete. Every write names the version it read.
4. Readiness is a view, the steps are calculated in Go. Nothing of it is stored.
5. Retention: the worker no longer deletes items without a run; docs of ADR-0027 and the runbook follow.
6. Tests: make backlog-test on a throwaway Postgres, migration tests for old data and refusals, recorded-data-test for retention. Docs, schema diagram, rule in dev/affected.
<!-- SECTION:PLAN:END -->
