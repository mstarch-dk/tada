---
id: TASK-21.27
title: Checks that follow the type of work, the plan and the change
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T21:07:54Z'
updated_date: '2026-12-25T10:02:52Z'
field_updated_at:
  status: '2026-12-25T09:28:51.763Z'
  assignee: '2026-12-25T08:32:13.046Z'
  labels: '2026-12-23T20:38:53.319Z'
  content: '2026-12-25T10:02:52.696Z'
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
modified_files:
  - cmd/tada/change.go
  - cmd/tada/change_test.go
  - definitions/gates/changed_lines.yaml
  - definitions/gates/existing_tests.yaml
  - definitions/gates/only_tests.yaml
  - definitions/gates/reproduction.yaml
  - definitions/gates/test_integrity.yaml
  - definitions/gates/unchanged_tests.yaml
  - definitions/schemas/gate.schema.json
  - docs/adr/0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
  - >-
    docs/adr/0045-a-gate-on-the-tests-themselves-with-one-exception-from-the-plan.md
  - docs/architecture/pipeline.md
  - docs/capabilities/README.md
  - docs/guide/decide.md
  - docs/limits/README.md
  - docs/limits/limits.yaml
  - docs/threat-model.md
  - internal/bugfix/README.md
  - internal/bugfix/handover.go
  - internal/bugfix/plan.go
  - internal/definition/README.md
  - internal/definition/check.go
  - internal/definition/definition.go
  - internal/definition/definition_test.go
  - internal/definition/load.go
  - internal/definition/testdata/good/gates/tests.yaml
  - internal/gates/README.md
  - internal/gates/applies.go
  - internal/gates/applies_test.go
  - internal/gates/existing.go
  - internal/gates/gates.go
  - internal/gates/gates_test.go
  - internal/gates/integrity/golang.go
  - internal/gates/integrity/gorename.go
  - internal/gates/integrity/integrity.go
  - internal/gates/integrity/integrity_test.go
  - internal/gates/integrity/leaveout.go
  - internal/gates/integrity/pyrename.go
  - internal/gates/integrity/python.go
  - internal/gates/integrity/pythonlines.go
  - internal/gates/integrity/rename.go
  - internal/gates/integrity/rename_test.go
  - internal/gates/judge.go
  - internal/gates/plan.go
  - internal/gates/plan_test.go
  - internal/gates/repository.go
  - internal/gates/rule/results.go
  - internal/gates/rule/rule.go
  - internal/gates/rule/rule_test.go
  - internal/gates/rule/when.go
  - internal/gates/size.go
  - internal/gates/testintegrity.go
  - internal/gates/unit_test.go
  - internal/gen/proto/tada/v1/change.pb.go
  - internal/promotion/api.go
  - internal/promotion/change.go
  - internal/promotion/github_test.go
  - proto/tada/v1/change.proto
  - web/src/App.test.tsx
  - web/src/gen/tada/v1/change_pb.ts
  - web/src/run.tsx
  - db/migrations/00039_warned_gate_results.sql
  - internal/artifact/schemas/gate-results.v3.schema.json
  - internal/artifact/schema.go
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
  - at: '2026-12-25T09:28:51Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5, 6, 7]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
ADR-0039 lets one pipeline do all supported types. What has to be shown depends on the type that a person confirmed, the criteria and the change. A plan can only add checks.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A gate definition can have an expression when, compiled at loading, that sees the type, whether there are criteria, the types in the plan and facts about paths
- [x] #2 tada asks it with and without the plan, and a gate applies if one answer is yes, shown with a hostile plan
- [x] #3 New gates: at most 400 changed lines for a small feature, only test files for a test addition, no existing test changed for a refactoring
- [x] #4 existing_tests leaves out exactly the tests that the plan names with a criterion, never for a refactoring, and the result lists them
- [x] #5 The evidence says which gates did not apply and why; a bug fix keeps its seven gates
- [x] #6 A pure rename in existing tests passes test_integrity and existing_tests, for every type and also a refactoring, without an entry in the plan. The renamed thing is declared in the code of the product and not in a test, its old name is gone and its new name did not exist on main, and the tests differ in nothing but this name. existing_tests runs the tests of main with the same rename, and the approver sees the list of renames
- [x] #7 Seeded cheats with a rename are refused, in make test: another assertion, a function that existed already, a name that is replaced in some places only, a changed text or number, a new skip, and a renamed test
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

2026-12-25: built. A bug fix keeps every gate that it had, which are nine by now and not seven. An item without a confirmed type, and a rule when that ends with an error, get every gate. changed_lines, only_tests and unchanged_tests are in no pipeline yet; 21.23 puts them into its own, and has to let promotion accept gates that did not apply, because it asks for all of gates.All. unchanged_tests also refuses new assertions in an existing test. A place that tada cannot follow keeps the old name, so the test counts as changed. Moved files and packages stay refused; the recommendation to the owner is in the pull request (mstarch-dk/tada#127).

2026-12-25, decided by the owner: gates should not all have a veto. A gate definition can have on_failure: warn; the outcome is then warned and the change goes on. changed_lines and only_tests warn. The nine gates of today still block; which of them should only warn, and approving in spite of a failed gate, is not decided. Migration 00039, gate-results version 3.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The confirmed type decides which gates apply, through a rule when in a gate definition that tada asks without and with the plan; the gate report lists what did not apply and why. New gates: changed_lines, only_tests, unchanged_tests. existing_tests leaves out the tests that gates.AllowedTests allows and that changed. A pure rename of something in the product passes for every type, and the approver sees the names on the page, in tada review and in the pull request. Evidence: make check passed on f1e5577 with dev-e2e, promotion-test, bugfix-test and gates-test (TestExistingTests in sandboxes); TestApplying has the hostile plans, TestRenames and TestRenameCheats the renames, for Go and Python. kill-test was only recommended and did not run. Open for the owner: moved files and packages.

After the first review: a gate can only warn (on_failure: warn), and changed_lines and only_tests do. The approver sees warnings before the change, the reviewer gets them, and the pull request names the gates. Evidence: all slow suites that this needs, and bugfix-test, passed on 0694ff5; after the merge of main the quick checks, web-test and migrations-test passed on 1b58d58.
<!-- SECTION:FINAL_SUMMARY:END -->
