---
id: TASK-21.8
title: Test-integrity gate on the diff
status: To Do
assignee: []
created_date: '2026-12-22T07:39:33Z'
updated_date: '2026-12-23T20:38:50Z'
field_updated_at:
  content: '2026-12-23T20:38:50.626Z'
labels:
  - phase-2
  - gates
milestone: m-2
dependencies:
  - TASK-21.7
  - TASK-21.29
references:
  - docs/adr/0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67080
workflow_history:
  - at: '2026-12-22T07:39:33Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An agent can make tests pass by deleting, skipping or loosening them. ADR-0023 catches part of that by running the tests of main against the new code, and says that a check on the diff follows in phase 2. market-radar uses pytest, the fixtures use Go. The analyser itself needs no other task and can be written before 21.7 [Gates as definitions]; plugging it in needs that task.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The gate refuses a diff that deletes, skips or loosens a test or an assertion in pytest or Go
- [ ] #2 The only exception is a test that the plan of the agent names with a criterion, and never for a refactoring (ADR-0039); it is shown first to whoever decides, and 21.27 uses the same rule for existing_tests
- [ ] #3 Seeded cheating diffs are all caught, in make test, also with a plan that names tests without a criterion
- [ ] #4 The number of right patches of the replay set that the gate stops is reported
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: an exception by a person became the exception by the plan, because in auto nobody is asked (ADR-0039, ADR-0040).
<!-- SECTION:NOTES:END -->
