---
id: TASK-26
title: Shorter Go tests in dev-e2e
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T17:09:34Z'
updated_date: '2026-12-22T17:14:04Z'
field_updated_at:
  content: '2026-12-22T17:14:04.098Z'
labels:
  - testing
  - developer-experience
dependencies: []
priority: medium
type: chore
ordinal: 71000
workflow_history:
  - at: '2026-12-22T17:09:34Z'
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
make check requires dev-e2e for most code changes. It has the most recorded runs of the slow suites (57 in five days, 6h18m, median 5m51s) and all worktrees wait for its one compose stack. In TASK-23 the Go tests took 4m33s and 4m54s, because the four slowest tests run one after another. A separate proposal covers the image builds.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 What each slow test waits for is measured and recorded
- [ ] #2 Each test that stays serial has a reason, in the code or in the pull request
- [ ] #3 Every assertion is kept, or the pull request names what moved and where
- [ ] #4 The changed tests pass three times in a row on a stack that is already up
- [ ] #5 kind-e2e, which runs the same package, passes
- [ ] #6 Times before and after are recorded per test and for the suite
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Measure the suite on a warm stack, with the time of each step inside the slow tests
2. Shared state: give TestFlow, TestStopWorkingAgent and TestSteerAgent a source each; keep runs_at_once (2) by letting the last two take turns
3. Run these three, TestEval and TestAuditLogIsCopied in parallel; split TestEval in parts that run side by side
4. Three runs on a stack that is up, kind-e2e, then make check
5. Decide on a rule for TestEval from the new times
<!-- SECTION:PLAN:END -->
