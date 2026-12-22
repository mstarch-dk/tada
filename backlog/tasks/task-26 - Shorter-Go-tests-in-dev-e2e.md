---
id: TASK-26
title: Shorter Go tests in dev-e2e
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T17:09:34Z'
updated_date: '2026-12-22T18:09:38Z'
field_updated_at:
  status: '2026-12-22T18:09:38.373Z'
  content: '2026-12-22T18:09:38.726Z'
labels:
  - testing
  - developer-experience
dependencies: []
modified_files:
  - dev/e2e/canary_test.go
  - dev/e2e/eval_test.go
  - dev/e2e/flow_test.go
  - dev/e2e/rights_test.go
  - dev/e2e/steer_test.go
  - dev/e2e/run.sh
  - internal/evals/check.go
  - docs/dev-setup.md
priority: medium
type: chore
ordinal: 71000
workflow_history:
  - at: '2026-12-22T17:09:34Z'
    status: In Progress
  - at: '2026-12-22T18:09:38Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5, 6]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
make check requires dev-e2e for most code changes. It has the most recorded runs of the slow suites (57 in five days, 6h18m, median 5m51s) and all worktrees wait for its one compose stack. In TASK-23 the Go tests took 4m33s and 4m54s, because the four slowest tests run one after another. A separate proposal covers the image builds.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 What each slow test waits for is measured and recorded
- [x] #2 Each test that stays serial has a reason, in the code or in the pull request
- [x] #3 Every assertion is kept, or the pull request names what moved and where
- [x] #4 The changed tests pass three times in a row on a stack that is already up
- [x] #5 kind-e2e, which runs the same package, passes
- [x] #6 Times before and after are recorded per test and for the suite
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Measure the suite on a warm stack, with the time of each step inside the slow tests
2. Shared state: give TestFlow, TestStopWorkingAgent and TestSteerAgent a source each; keep runs_at_once (2) by letting the last two take turns
3. Run these three, TestEval and TestAuditLogIsCopied in parallel; split TestEval in parts that run side by side
4. Three runs on a stack that is up, kind-e2e, then make check
5. Decide on a rule for TestEval from the new times
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Where the time goes, on a warm stack (one run, partly beside other suites):
- TestEval: sandboxes. Four evaluations one after another: check about 10 sandboxes in turn; 21 answers of the model stand-in; a replay that fails after three tries; the agent for 7 cases in two waves, each about 20 s of gates and 26 s of OpenHands.
- TestFlow: OpenHands starts for about 17 s, gates take 16 s. TestStopWorkingAgent (twice) and TestSteerAgent wait for the same start of OpenHands.
- TestAuditLogIsCopied: audit-copier looks every 10 s. TestSandboxNetwork: starts of sandboxes, and time limits of wget and nc.
No test waited for an image or snapshot build on a warm stack.

Shared state: two runs at once (runs_at_once), staging of acme/go-stockroom, and runs found by their source. Each test has a source of its own now. TestSteerAgent began once while the change of TestFlow was in staging and waited 50 s for a new baseline, so these tests wait until it is out.
The canary search now looks for the objects of its own run, because other runs write objects at the same time.

Found on the way: tada eval check started git before the sandbox, and git was cut off 5 s after its end (WaitDelay), so a slow start gave a truncated tar. Fixed in internal/evals/check.go. internal/environment/readiness.go has the same pattern.

Measured on 2026-12-22 beside a pilot-test: one after another 276 s; side by side 103, 103 and 104 s, all passed.
No rule for TestEval: it ends about 15 s after the other tests, so leaving it out saves little.

Later measurements, on 2bb4c47 with main merged:
- Without a kind cluster: 110 s side by side.
- With the kind cluster running: 286 s one after another, 179 s side by side. Many starts of sandboxes at once are then slower; why is not known.
- First run after an image changed: 215 s in make check (kind cluster running). TestFlow and TestStopWorkingAgent then each wait about 82 s for a new baseline. The first run with the old tests took 420 s, on an empty Docker.
kind-e2e passed with 147 s of Go tests; there is no time from before.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The slow Go tests of dev-e2e run side by side: 103 to 110 s instead of 276 s, or 179 s instead of 286 s while a kind cluster runs. No assertion moved to another suite. tada eval check no longer cuts off the files of a case when a sandbox starts slowly. make check passed on 2bb4c47 with dev-e2e and kind-e2e. Open: internal/environment/readiness.go has the same bug.
<!-- SECTION:FINAL_SUMMARY:END -->
