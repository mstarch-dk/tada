---
id: TASK-29.1
title: 'Backlog: data model and rules'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T20:42:38Z'
updated_date: '2026-12-22T22:35:49Z'
field_updated_at:
  status: '2026-12-22T22:35:49.756Z'
  assignee: '2026-12-22T21:30:32.366Z'
  content: '2026-12-22T22:35:49.756Z'
labels:
  - backlog
  - data
dependencies: []
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
modified_files:
  - GNUmakefile
  - Makefile
  - db/migrations/00022_backlog.sql
  - db/migrations/README.md
  - db/queries/backlog.sql
  - db/queries/evals.sql
  - db/queries/promotion.sql
  - db/queries/recorded_data.sql
  - db/queries/runs.sql
  - dev/affected/affected_test.go
  - dev/affected/rules.go
  - dev/e2e/credentials_test.go
  - dev/e2e/gateway_test.go
  - dev/schema/main.go
  - dev/schema/migrations_test.go
  - dev/schema/rights_test.go
  - docs/adr/0027-who-may-read-recorded-data-and-how-long-it-is-kept.md
  - docs/architecture/pipeline.md
  - docs/architecture/schema.md
  - docs/dev-setup.md
  - docs/user-stories.md
  - internal/README.md
  - internal/auth/auth_test.go
  - internal/auth/roles.go
  - internal/backlog/README.md
  - internal/backlog/backlog.go
  - internal/backlog/database_test.go
  - internal/backlog/edit.go
  - internal/backlog/read.go
  - internal/backlog/request.go
  - internal/bugfix/api.go
  - internal/gen/db/backlog.sql.go
  - internal/gen/db/evals.sql.go
  - internal/gen/db/models.go
  - internal/gen/db/promotion.sql.go
  - internal/gen/db/recorded_data.sql.go
  - internal/gen/db/runs.sql.go
  - internal/promotion/api.go
  - internal/recordeddata/database_test.go
  - internal/recordeddata/keeper.go
  - internal/runcontrol/runcontrol.go
  - internal/runcreds/forgejo_test.go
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
  - at: '2026-12-22T22:07:43Z'
    checked: {ac: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10]}
  - at: '2026-12-22T22:35:49Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
work_items has no number, parent, dependency, priority, criteria, notes or questions, so nothing can be planned with it. The rules belong in one package, because the API, MCP and later the tools for agents must all obey the same ones.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A migration adds the fields and relations of ADR-0038, and the work items and runs that exist stay valid
- [x] #2 A circle in parent or blocked-by, a second use of a number, and a link to an item of another repository are refused by the database or the package
- [x] #3 A write with an old version is refused, and two callers cannot take the same item, shown in a test with both at once
- [x] #4 Every change of a field is in the history with who, when, before and after
- [x] #5 Ready and blocked items, and the steps by dependency, are calculated and not stored
- [x] #6 Items without a run are no longer deleted after 180 days; runs and transcripts keep their periods
- [x] #7 The schema diagram shows the new tables
- [x] #8 An item can be marked as for a person, and such an item cannot be released
- [x] #9 Requests are stored apart from items with question, scope, answer and reason; an item can wait for several, and one request can hold several items
- [x] #10 Only a person can answer a request, and withdrawing a yes holds back items that have not begun, shown in a test
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Migration 00022: extend work_items (number, type, parent, milestone, priority, rank, due date, labels, links, plan, notes, final summary, for a person, taken, release, version) and add tables for relations, criteria, questions, comments, assignees, milestones, requests, actors, numbers and history. Existing items get a number and a first history entry.
2. The database enforces what must hold whoever writes: numbers used once, same repository, no circles, version, history of every field (triggers, so that the run machinery is covered too), no release of an item for a person, no deletion past the function for it.
3. Package internal/backlog: actors (person, assistant, run, tada) with the table of ADR-0038, Create, Edit, Take, Release, requests, milestones, Get, List, Flow, Delete. Every write names the version it read.
4. Readiness is a view, the steps are calculated in Go. Nothing of it is stored.
5. Retention: the worker no longer deletes items without a run; docs of ADR-0027 and the runbook follow.
6. Tests: make backlog-test on a throwaway Postgres, migration tests for old data and refusals, recorded-data-test for retention. Docs, schema diagram, rule in dev/affected.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Details that ADR-0038 left open, and what was chosen:

- Only the state done frees the items that wait. An item blocked by a declined one stays blocked until a person changes the relation.
- Taking an item ends its release. Taking over must be said explicitly, also by the same person.
- An item with children is not released and never startable; its children are.
- A request that widens rights needs an administrator. That is assumed unless a person or tada says otherwise.
- The same question for the same item reuses the request, also after a no. A yes for one item covers no other. Only a person ends a wait.
- Criteria keep their numbers when one is removed.
- Only the mode manual can be released until the permission per repository of ADR-0040 exists. The only release type is bug_fix.
- An item whose run failed needs a new release.
- Numbers are flat. The prefix comes from the name of the repository, for example MR or TADA.
- The type of a work item is now one of feature, bug, enhancement, task, chore, docs and spike. An insert of bug_fix becomes bug, so an older service keeps working during an update.
- Reading by agents is refused until 29.7 [Agents read the backlog]. Closing notes are left to 29.8 [Closing notes]. A run may propose five drafts, and raises requests only for its own item.
- Items of tada eval stay too, because the deletion after 180 days is gone.
- A write of a service that names nobody is in the history as tada.
- A service can no longer delete a work item. Tests that delete one clean up as the administrator.

The model was compared with the JSON of all 124 tasks of this repository. Every field had a place. No import was run; that is 29.3 [Import].

The migration was 00021 at first. It became 00022, because 21.26 [Interpreter, gates and artifacts] has a 00021 too.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Migration 00022 and the package internal/backlog hold the data and the rules of the shared backlog of ADR-0038. The database enforces what must hold whoever writes; the package decides who may do what.

Evidence for the criteria, all in internal/backlog/database_test.go unless named:
1. TestEveryField, and the migration tests in dev/schema for old items and runs
2. TestCircles, TestCircleAtOnce, TestNumbers, TestOtherRepository
3. TestOldVersion, TestTakeAtOnce, TestTakeAgainstRun
4. TestHistory
5. TestReadyAndFlow, and the view item_readiness
6. internal/recordeddata/database_test.go
7. docs/architecture/schema.md
8. TestForPerson
9. TestRequests, TestSameQuestion
10. TestRequests, TestWhoMayDoWhat

make check passed on bffcf51. Skipped although recommended: kind-e2e (dev-e2e applies the same migration and roles) and kill-test (the recovery of a run is unchanged).

To know: a service can no longer delete a work item, items without a run stay, and bug_fix is now bug as the type of an item.
<!-- SECTION:FINAL_SUMMARY:END -->
