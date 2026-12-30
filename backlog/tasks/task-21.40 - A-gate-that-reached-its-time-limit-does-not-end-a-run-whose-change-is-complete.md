---
id: TASK-21.40
title: A gate that reached its time limit does not end a run whose change is complete
status: Done
assignee:
  - '@claude'
created_date: '2026-12-30T14:22:57Z'
updated_date: '2026-12-30T20:40:42Z'
field_updated_at:
  content: '2026-12-30T20:40:42.480Z'
  status: '2026-12-30T20:40:42.480Z'
labels:
  - phase-2
milestone: m-2
dependencies: []
references:
  - internal/pipeline/plan.go
  - internal/gates/gates.go
  - docs/adr/0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md
modified_files:
  - cmd/orchestrator-worker/gates.go
  - cmd/orchestrator-worker/quickgates_test.go
  - cmd/orchestrator-worker/work_test.go
  - docs/adr/0034-a-gate-is-a-check-in-code-and-a-pass-rule-in-cel.md
  - docs/architecture/pipeline.md
  - docs/guide/runs.md
  - docs/limits/README.md
  - docs/limits/limits.yaml
  - internal/environment/environment.go
  - internal/environment/results.go
  - internal/environment/results_test.go
  - internal/gates/README.md
  - internal/gates/gates.go
  - internal/gates/gates_test.go
  - internal/gates/plan.go
  - internal/gates/unit_test.go
  - internal/pipeline/README.md
  - internal/pipeline/activities.go
  - internal/pipeline/gates.go
  - internal/pipeline/pipeline.go
  - internal/pipeline/plan.go
  - internal/pipeline/takeover.go
  - internal/pipeline/wait.go
  - internal/pipeline/workflow.go
  - internal/pipeline/workflow_test.go
parent_task_id: TASK-21
priority: high
type: bug
ordinal: 180000
workflow_history:
  - at: '2026-12-30T14:22:58Z'
    status: In Progress
  - at: '2026-12-30T20:36:43Z'
    checked: {ac: [1, 2, 3, 4, 5, 6, 7]}
  - at: '2026-12-30T20:40:42Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Seen on the pilot on 2026-12-30, in the first real run of the pipeline work on market-radar (run 01a2c694-4411-7621-9666-dfd081ea1ff1, item TASK-10 there). The agent made a complete change. The gate tests failed, because an existing test that the change does not touch hung until the limit of 30 minutes. In the next try the agent tested its work again, found nothing to repair and changed nothing. tada ended the run with 'the agent finished without a change, but its plan has one' and gave the item to a person. A new run starts from nothing, so the work and more than an hour were lost. howEnded in internal/pipeline/plan.go accepts unchanged work after a pause and after a finding of the reviewer, but not after a gate that gave no verdict. The danger of a repair is that a real failure passes by repetition. Found in 21.24 [Security review of the general pipeline].
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 After a gate that only reached its time limit, a try that rightly changes nothing sends the same change to the gates again; a test shows the failure on the old code
- [x] #2 tada repeats such gates once in a run by itself, before an agent works again
- [x] #3 A test that failed, also next to one that hung, is never repeated on the same change
- [x] #4 The limit of three tries stays, and the end after it names the time limit as the reason
- [x] #5 The record and the approver see that the gates were repeated, and why
- [x] #6 All recorded histories of Temporal still replay
- [x] #7 The guide, the diagrams, the map of limits and ADR-0034 describe it, the ADR with the yes of the owner
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
Rule: a gate ended without a verdict only if a command with tests reached its time limit (exit code 124 or 137, and it ran for at least timeout_minutes), and nothing else speaks against the change: no failed test, no test that is newly skipped, no other gate that failed. Only tests and existing_tests can end like this. Everything else is a verdict as before. That includes a sandbox that ended at its limit on memory or processes (noExit), which ADR-0034 calls a failed gate, and reproduction, where a test that hangs on the old code is something for the agent to repair.

1. internal/gates: Report says whether it ended without a verdict, from the exit codes, the times and the comparisons. The outcome stays failed, so no change can pass by it.
2. internal/pipeline, the gate step: after the first such end in a run, tada runs the gates once more on the same commit, as a new step with a report of its own, before an agent works. Once for each run, kept in Progress. It is not a try. As a step of its own, each round of gates has its own sign of life, so the limit of 90 minutes without one does not end the run.
3. internal/pipeline/plan.go: if the last gates still had no verdict and the agent leaves no patch and a usable plan with a change, the try ends as endUnchanged, and the gates look at the same change in the next round. That uses up a try. The limit of three stays. So the same change is judged at most four times in a run.
4. After the third try, the run ends as it does now after a gate that failed, with the reason that the tests reached their time limit, and not that the agent made no change. The gate tests still blocks: nobody can accept it.
5. The agent reads in the feedback that the tests reached the time limit twice, that it must look for the cause in its change first, and that it may leave the change as it is and say why in its plan.
6. Record: the first step stays failed with its reason. The next step of gates and its result say that tada repeated them, and why, also under "not checked" for the approver: a test that hangs only sometimes can be a fault of the change.
7. Replay: new fields are omitted when empty, and an old history has none, so the workflow asks for no other activity. TestReplay must pass on all old histories. Record a new history only if the real run in make bugfix-test can make one cheaply. The old workflow BugFix never repeats.
8. Tests: the case of 2026-12-30 on takePlan (fails on the old code); the workflow with a hang once, always, and in the last try; gates with a hang alone, a hang and a failed test, a fast exit with 124, and noExit. Then make check once, on the combination.
9. Docs: docs/guide/runs.md, docs/architecture/pipeline.md, docs/limits, the READMEs of internal/pipeline and internal/gates, and ADR-0034 after the yes of the owner.

Not in this task: the prepared row (RowGates), build and lint at their time limit, and the test of market-radar that hangs (its own TASK-12).

Proposed text of ADR-0034, How they judge, point 3 (now: After a failure the agent tries again, with the output. After the third try, a person takes over. A protected path or refused work goes to a person at once.):
After a failure the agent tries again, with the output. After the third try, a person takes over. A protected path or refused work goes to a person at once. Tests that only reached their time limit gave no verdict: tada repeats the gates once in a run by itself, and again when the agent finds nothing to repair, which uses up a try. A test that failed is never repeated on the same change.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-30: pull request mstarch-dk/tada#224. The required suites passed on 4d12a107: backlog-test, dev-e2e, bugfix-test, gates-test and environment-test. kind-e2e and kill-test were only recommended and did not run. TestHang in bugfix-test plays the case of the pilot; on the old behaviour it ended with 'the agent finished without a change, but its plan has one'. TestHang in gates-test found that a Go report calls a test that was still running failed, so internal/environment now keeps such tests apart. A JUnit report is missing after a hang, so nobody knows then whether a test failed before. No new history of Temporal was recorded. Set to Done after the merge.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Tests that only reach their time limit no longer end a run whose change is complete: tada repeats the gates once in a run, and an agent may then leave its change as it is. A test that failed is never repeated on the same change. Merged on 2026-12-30 with mstarch-dk/tada#224; the required suites passed on 4d12a107. The pilot gets it with its next update.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-30T14:23:38Z by @claude

> Is the plan accepted, with the new text of ADR-0034, How they judge, point 3?

Answered 2026-12-30T14:23:39Z by @mstarch

> Yes, both. The owner said on 2026-12-30: Accept both.
<!-- SECTION:QUESTIONS:END -->
