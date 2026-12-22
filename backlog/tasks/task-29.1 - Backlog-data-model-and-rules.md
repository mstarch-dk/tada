---
id: TASK-29.1
title: 'Backlog: data model and rules'
status: To Do
assignee: []
created_date: '2026-12-22T20:42:38Z'
updated_date: '2026-12-22T21:19:08Z'
field_updated_at:
  content: '2026-12-22T21:19:08.057Z'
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
