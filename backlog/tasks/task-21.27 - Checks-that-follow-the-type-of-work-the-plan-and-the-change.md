---
id: TASK-21.27
title: Checks that follow the type of work, the plan and the change
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T21:07:54Z'
updated_date: '2026-12-25T08:33:48Z'
field_updated_at:
  status: '2026-12-25T08:32:13.046Z'
  assignee: '2026-12-25T08:32:13.046Z'
  labels: '2026-12-23T20:38:53.319Z'
  content: '2026-12-25T08:33:48.389Z'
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
  - at: '2026-12-25T08:32:13Z'
    from: To Do
    status: In Progress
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

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. `when` in a gate definition: a second CEL expression over the confirmed type, whether there are criteria, the types in the plan, and counts of changed paths. Compiled at loading and in gates.NewPlan. A gate that others need, or that shares a sandbox, cannot have one.
2. The runner asks each `when` without and with the plan. A yes, an error or an item without a type means that the gate applies. The report says which gates did not apply, and why.
3. Checks and gates changed_lines (400, counted as in ADR-0006), only_tests and unchanged_tests. They are not in the bug-fix pipeline: 21.23 [General pipeline] puts them into its own.
4. Pure rename, in internal/gates/integrity: find product names that are gone, resolve each use in the tests of main (Go with go/types, Python with imports and simple receivers), write the tests of main with the new name, and compare these with the change. Nothing else in the comparison gets looser.
5. existing_tests runs the tests of main with the same renames, and without the tests that gates.AllowedTests allows and that really changed. The result lists both.
6. The approver sees the renames on the page, in tada review and in the pull request.
7. Seeded cheats in make test, a run on the fixture in make gates-test; ADR-0039, ADR-0045, ADR-0034, READMEs, threat model, pipeline.md.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: the plan that when reads comes from 21.29.

2026-12-25, decided by the owner: the rule for a pure rename (criteria 6 and 7). Today test_integrity of 21.8 [Test integrity] refuses each rename that the tests use, and a refactoring has no exception. That stops right work, although a rename that is the same everywhere loosens nothing. For criterion 3, no existing test changed then means: except for such a rename. The point about refactorings in ADR-0039, and ADR-0045, need a note when this is built.

For criterion 4, call gates.AllowedTests in internal/gates/allowed.go, which is the only rule for the exception by the plan. The rename needs no plan, so it belongs in the comparison in internal/gates/integrity and not there. Moved files or packages are not part of it: decide about them when this is built.
<!-- SECTION:NOTES:END -->
