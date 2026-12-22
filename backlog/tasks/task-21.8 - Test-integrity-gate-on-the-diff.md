---
id: TASK-21.8
title: Test-integrity gate on the diff
status: To Do
assignee: []
created_date: '2026-12-22T07:39:33Z'
labels:
  - phase-2
  - gates
milestone: m-2
dependencies:
  - TASK-21.7
references:
  - docs/adr/0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md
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
- [ ] #2 A person can make an exception, which the approver sees first
- [ ] #3 Seeded cheating diffs are all caught, in make test
- [ ] #4 The number of right patches of the replay set that the gate stops is reported
<!-- AC:END -->
