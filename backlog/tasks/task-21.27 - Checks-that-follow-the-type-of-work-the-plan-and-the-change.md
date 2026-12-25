---
id: TASK-21.27
title: Checks that follow the type of work, the plan and the change
status: To Do
assignee: []
created_date: '2026-12-22T21:07:54Z'
updated_date: '2026-12-25T08:24:30Z'
field_updated_at:
  labels: '2026-12-23T20:38:53.319Z'
  content: '2026-12-25T08:24:30.247Z'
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
  - >-
    docs/adr/0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md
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
- [ ] #6 A pure rename in existing tests passes test_integrity and existing_tests, for every type and also a refactoring, without an entry in the plan. The renamed thing is declared in the code of the product and not in a test, its old name is gone and its new name did not exist on main, and the tests differ in nothing but this name. existing_tests runs the tests of main with the same rename, and the approver sees the list of renames
- [ ] #7 Seeded cheats with a rename are refused, in make test: another assertion, a function that existed already, a name that is replaced in some places only, a changed text or number, a new skip, and a renamed test
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: the plan that when reads comes from 21.29.

2026-12-25, decided by the owner: the rule for a pure rename (criteria 6 and 7). Today test_integrity of 21.8 [Test integrity] refuses each rename that the tests use, and a refactoring has no exception. That stops right work, although a rename that is the same everywhere loosens nothing. For criterion 3, no existing test changed then means: except for such a rename. The point about refactorings in ADR-0039, and ADR-0045, need a note when this is built.

For criterion 4, call gates.AllowedTests in internal/gates/allowed.go, which is the only rule for the exception by the plan. The rename needs no plan, so it belongs in the comparison in internal/gates/integrity and not there. Moved files or packages are not part of it: decide about them when this is built.
<!-- SECTION:NOTES:END -->
