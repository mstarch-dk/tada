---
id: TASK-21.7
title: Gates as definitions, with CEL policy and evidence
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:32Z'
updated_date: '2026-12-22T15:39:25Z'
field_updated_at:
  status: '2026-12-22T15:39:25.971Z'
  assignee: '2026-12-22T11:57:57.155Z'
  content: '2026-12-22T15:39:25.971Z'
labels:
  - phase-2
  - gates
milestone: m-2
dependencies:
  - TASK-21.3
references:
  - docs/adr/0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md
  - internal/gates/README.md
  - docs/adr/0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md
modified_files:
  - cmd/orchestrator-worker/gates.go
  - cmd/tada/change_test.go
  - db/migrations/00017_quarantined_gate_results.sql
  - definitions/README.md
  - definitions/gates/build.yaml
  - definitions/gates/changed_files.yaml
  - definitions/gates/existing_tests.yaml
  - definitions/gates/lint.yaml
  - definitions/gates/reproduction.yaml
  - definitions/gates/secrets.yaml
  - definitions/gates/tests.yaml
  - definitions/quarantine/README.md
  - definitions/quarantine/embed.go
  - definitions/schemas/gate.schema.json
  - dev/affected/rules.go
  - dev/schema/migrations_test.go
  - docs/adr/0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md
  - docs/adr/0030-a-small-definition-language-of-four-kinds-and-seven-steps.md
  - docs/adr/0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md
  - docs/adr/README.md
  - docs/architecture/pipeline.md
  - go.mod
  - go.sum
  - internal/README.md
  - internal/definition/README.md
  - internal/definition/catalog.go
  - internal/definition/check.go
  - internal/definition/definition.go
  - internal/definition/definition_test.go
  - internal/definition/load.go
  - internal/definition/shipped_test.go
  - internal/definition/testdata/good/gates/review.yaml
  - internal/definition/testdata/good/gates/secrets.yaml
  - internal/definition/testdata/good/gates/tests.yaml
  - internal/gates/README.md
  - internal/gates/files.go
  - internal/gates/gates.go
  - internal/gates/gates_test.go
  - internal/gates/judge.go
  - internal/gates/plan.go
  - internal/gates/plan_test.go
  - internal/gates/quarantine.go
  - internal/gates/rule/results.go
  - internal/gates/rule/rule.go
  - internal/gates/rule/rule_test.go
  - internal/gates/secrets.go
  - internal/gates/store.go
  - internal/gates/unit_test.go
  - internal/promotion/change.go
  - internal/promotion/forgejo_test.go
  - internal/promotion/github_test.go
  - internal/artifact/schemas/gate-results.v2.schema.json
  - internal/artifact/schema.go
  - internal/evals/gates.go
  - internal/artifact/store_test.go
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67070
workflow_history:
  - at: '2026-12-22T07:39:33Z'
    status: To Do
  - at: '2026-12-22T11:57:57Z'
    from: To Do
    status: In Progress
  - at: '2026-12-22T13:36:45Z'
    checked: {ac: [1, 2, 3, 4]}
  - at: '2026-12-22T15:39:25Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The seven gates of ADR-0023 are code. Phase 2 adds at least five more, and plan v3 section 6.1 wants gates as definitions whose pass rule is CEL over typed results, with stored evidence. This task moves the existing gates without changing what they decide, so that the new gates (21.8 [Test integrity], 21.11 [Coverage], 21.12 [Dependencies], 21.16 [Traceability]) plug in. Plan v3 also wants a flaky test to be a distinct outcome from a real failure, with a quarantine list per repository; today a known failure of main may fail again, but nothing names a test as flaky.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The seven gates of ADR-0023 are gate definitions, and their pass rules are CEL expressions over typed results
- [x] #2 Each result keeps its evidence, the tree hash and what was not checked, as today
- [x] #3 On the fixture scenarios the gates decide exactly as before, shown by make gates-test or its successor
- [x] #4 A quarantine list per repository makes a failure of a listed test a distinct outcome, shown to the approver, and only a person changes the list
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. internal/gates/rule: the typed result of each check, and pass rules in CEL (cel-go) compiled against that type, with a cost limit. No outputs of untrusted code are visible to a rule.
2. Definition language: a required field pass in gate definitions; the validator compiles it against the result of its check, so a wrong field is refused with file and line.
3. internal/gates: checks in a registry with what they need; a Plan made from definitions and stages; the seven gates of phase 1 stay the default, and Runner, Change, Report and Decide keep their interface. The report keeps for each result the rule and the typed result it was applied to, so a decision can be repeated from the evidence.
4. definitions/quarantine/<environment>.yaml: exact test names with reason and date. Only a failure of a listed test of main counts, never a missing, skipped or new one. New outcome quarantined in gate_results (migration 00017), shown by tada review and in the pull request text. The list is a protected path of tada, so only a person changes it.
5. make gates-test: the existing scenarios unchanged, plus a quarantine scenario; unit tests for rules, plans and lists.
6. ADR-0034, pipeline.md, READMEs, make check.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Not here: the gates do not write the artifact gate-results of internal/artifact yet. Its schema has version 2 with the outcome quarantined, so the interpreter (TASK-21.5) can write it from gates.Report. internal/promotion still asks for the gates in gates.All; a gate of a later pipeline has to be added there (TASK-21.23).

Evidence:
- AC1: definitions/gates/*.yaml have the rule in pass; TestShipped, TestRules, TestPlan and TestBroken (make test).
- AC2: make gates-test checks for each row the tree, the evidence and what was not checked, and decides again from the stored rule and typed result.
- AC3: make gates-test passed on 760ca62 with the assertions of the earlier scenarios unchanged: seven cheating changes, the seeded defects, known failures, Node and memory.
- AC4: TestGates has a listed test that fails (quarantined in gate_results, with name and reason) and one that is deleted (still fails). TestShippedQuarantine shows that the list is a protected path; make promotion-test and TestPrintChange show what the approver sees.

Merged as https://github.com/mstarch-dk/tada/pull/80. When this task was closed on 2026-12-22, no run of bugfix-test was known on main with TASK-21.5 [PipelineInterpreter] in it as well. The interpreter does not pass its stages or write gate-results yet, although TASK-21.5 is closed.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The seven gates of ADR-0023 are a check in code plus a pass rule in CEL over its typed result (ADR-0034). The report keeps rule and result, so a decision can be repeated. gates.NewPlan takes the stages of a pipeline; without one, phase 1 runs as before. definitions/quarantine has a list per repository; a failure of a listed test ends as quarantined, lets the change go on and is shown to the approver. New module cel.dev/cel-go, migration 00017, version 2 of the artifact gate-results. Follow-ups: the interpreter passes its stages and writes gate-results (21.5), promotion asks for the gates of the pipeline instead of gates.All (21.23).
<!-- SECTION:FINAL_SUMMARY:END -->
