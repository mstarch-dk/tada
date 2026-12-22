---
id: TASK-21.7
title: Gates as definitions, with CEL policy and evidence
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:32Z'
updated_date: '2026-12-22T11:57:57Z'
field_updated_at:
  status: '2026-12-22T11:57:57.155Z'
  assignee: '2026-12-22T11:57:57.155Z'
  content: '2026-12-22T11:57:57.156Z'
labels:
  - phase-2
  - gates
milestone: m-2
dependencies:
  - TASK-21.3
references:
  - docs/adr/0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md
  - internal/gates/README.md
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The seven gates of ADR-0023 are code. Phase 2 adds at least five more, and plan v3 section 6.1 wants gates as definitions whose pass rule is CEL over typed results, with stored evidence. This task moves the existing gates without changing what they decide, so that the new gates (21.8 [Test integrity], 21.11 [Coverage], 21.12 [Dependencies], 21.16 [Traceability]) plug in. Plan v3 also wants a flaky test to be a distinct outcome from a real failure, with a quarantine list per repository; today a known failure of main may fail again, but nothing names a test as flaky.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The seven gates of ADR-0023 are gate definitions, and their pass rules are CEL expressions over typed results
- [ ] #2 Each result keeps its evidence, the tree hash and what was not checked, as today
- [ ] #3 On the fixture scenarios the gates decide exactly as before, shown by make gates-test or its successor
- [ ] #4 A quarantine list per repository makes a failure of a listed test a distinct outcome, shown to the approver, and only a person changes the list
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
