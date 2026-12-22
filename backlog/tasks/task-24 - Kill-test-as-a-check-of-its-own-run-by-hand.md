---
id: TASK-24
title: Kill test as a check of its own, run by hand
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T15:39:12Z'
updated_date: '2026-12-22T16:36:05Z'
field_updated_at:
  content: '2026-12-22T16:36:05.372Z'
  status: '2026-12-22T16:36:05.372Z'
  assignee: '2026-12-22T16:36:05.372Z'
labels: []
dependencies: []
references:
  - cmd/orchestrator-worker/flow_test.go
  - dev/affected/rules.go
priority: medium
type: chore
ordinal: 70000
workflow_history:
  - at: '2026-12-22T15:39:13Z'
    status: To Do
  - at: '2026-12-22T16:36:05Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
TestKill in cmd/orchestrator-worker/flow_test.go takes about 12 of the 20 minutes of a full bugfix-test (4 recorded results, 737 s median), and make check requires bugfix-test for each branch that touches the worker or the bug-fix flow. The owner decided on 2026-12-22 that a kill test for each task is overkill: it is run by hand instead. bugfix-test was the costliest local check: 28 recorded runs took 6 h 50 min from 2026-12-18 to 2026-12-22. Known risk: a change that breaks the recovery after a crash can reach main unnoticed until somebody runs the kill test. An earlier idea, a shorter heartbeat timeout in tests, is dropped: it needs a new setting in the worker, for a test that now runs seldom. The new target needs a line in TIMED of GNUmakefile, from TASK-23.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The kill test has a make target of its own, and bugfix-test no longer runs it
- [ ] #2 make check never requires the kill test; it recommends it for a change of the worker or the bug-fix flow, and WITH= runs it
- [ ] #3 The kill test still kills the worker in the same 16 cases, with the same assertions
- [ ] #4 The README and dev/bugfix/README.md say when to run it by hand
- [ ] #5 The time of bugfix-test is measured before and after, and is in the notes
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Makefile: target kill-test runs only TestKill on the same throwaway stack; bugfix-test skips it. TIMED in GNUmakefile gets kill-test.
2. dev/affected: kill-test has the files of bugfix-test, and a new field byHand limits it to MAYBE, also for a changed target of the Makefile and for pinned files. Unit tests for both.
3. README, dev/bugfix/README.md, internal/bugfix/README.md and docs/dev-parity.md: what kill-test shows and when to run it by hand.
4. Time before: the full runs that TASK-23 [Time of the checks] recorded. Time after: the bugfix-test of make check. Run kill-test once.
<!-- SECTION:PLAN:END -->
