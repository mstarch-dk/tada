---
id: TASK-21.27
title: Checks that follow the type of work, the plan and the change
status: To Do
assignee: []
created_date: '2026-12-22T21:07:54Z'
updated_date: '2026-12-23T20:38:53Z'
field_updated_at:
  labels: '2026-12-23T20:38:53.319Z'
  content: '2026-12-23T20:38:53.319Z'
labels:
  - gates
  - phase-2
milestone: m-2
dependencies:
  - TASK-21.26
  - TASK-21.29
references:
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 91000
workflow_history:
  - at: '2026-12-22T21:07:54Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
ADR-0039 lets one pipeline do all supported types. What has to be shown depends on the type that a person confirmed, the criteria and the change. A plan can only add checks.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A gate definition can have an expression when, compiled at loading, that sees the type, whether there are criteria, the types in the plan and facts about paths
- [ ] #2 tada asks it with and without the plan, and a gate applies if one answer is yes, shown with a hostile plan
- [ ] #3 New gates: at most 400 changed lines for a small feature, only test files for a test addition, no existing test changed for a refactoring
- [ ] #4 existing_tests leaves out exactly the tests that the plan names with a criterion, never for a refactoring, and the result lists them
- [ ] #5 The evidence says which gates did not apply and why; a bug fix keeps its seven gates
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: the plan that when reads comes from 21.29.
<!-- SECTION:NOTES:END -->
