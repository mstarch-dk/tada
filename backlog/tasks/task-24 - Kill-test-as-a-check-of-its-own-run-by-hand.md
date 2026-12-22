---
id: TASK-24
title: Kill test as a check of its own, run by hand
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T15:39:12Z'
updated_date: '2026-12-22T17:09:32Z'
field_updated_at:
  status: '2026-12-22T17:09:32.876Z'
  assignee: '2026-12-22T16:36:05.372Z'
  content: '2026-12-22T17:09:32.876Z'
labels: []
dependencies: []
references:
  - cmd/orchestrator-worker/flow_test.go
  - dev/affected/rules.go
modified_files:
  - Makefile
  - GNUmakefile
  - README.md
  - dev/README.md
  - dev/affected/rules.go
  - dev/affected/select.go
  - dev/affected/affected_test.go
  - dev/bugfix/README.md
  - internal/bugfix/README.md
  - docs/dev-parity.md
  - cmd/orchestrator-worker/flow_test.go
priority: medium
type: chore
ordinal: 70000
workflow_history:
  - at: '2026-12-22T15:39:13Z'
    status: To Do
  - at: '2026-12-22T16:36:05Z'
    from: To Do
    status: In Progress
  - at: '2026-12-22T16:54:19Z'
    checked: {ac: [1, 2, 3, 4, 5]}
  - at: '2026-12-22T17:09:32Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
TestKill in cmd/orchestrator-worker/flow_test.go takes about 12 of the 20 minutes of a full bugfix-test (4 recorded results, 737 s median), and make check requires bugfix-test for each branch that touches the worker or the bug-fix flow. The owner decided on 2026-12-22 that a kill test for each task is overkill: it is run by hand instead. bugfix-test was the costliest local check: 28 recorded runs took 6 h 50 min from 2026-12-18 to 2026-12-22. Known risk: a change that breaks the recovery after a crash can reach main unnoticed until somebody runs the kill test. An earlier idea, a shorter heartbeat timeout in tests, is dropped: it needs a new setting in the worker, for a test that now runs seldom. The new target needs a line in TIMED of GNUmakefile, from TASK-23.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The kill test has a make target of its own, and bugfix-test no longer runs it
- [x] #2 make check never requires the kill test; it recommends it for a change of the worker or the bug-fix flow, and WITH= runs it
- [x] #3 The kill test still kills the worker in the same 16 cases, with the same assertions
- [x] #4 The README and dev/bugfix/README.md say when to run it by hand
- [x] #5 The time of bugfix-test is measured before and after, and is in the notes
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Makefile: target kill-test runs only TestKill on the same throwaway stack; bugfix-test skips it. TIMED in GNUmakefile gets kill-test.
2. dev/affected: kill-test has the files of bugfix-test, and a new field byHand limits it to MAYBE, also for a changed target of the Makefile and for pinned files. Unit tests for both.
3. README, dev/bugfix/README.md, internal/bugfix/README.md and docs/dev-parity.md: what kill-test shows and when to run it by hand.
4. Time before: the full runs that TASK-23 [Time of the checks] recorded. Time after: the bugfix-test of make check. Run kill-test once.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Time of bugfix-test:
- Before, from the records of TASK-23 [Time of the checks]: 18 full runs that passed, median 20m21s, from 16m20s to 24m59s. The last three, with 16 cases in TestKill: 23m34s, 20m43s, 22m08s. These were imported from transcripts and can include waiting. The old suite was not run again.
- After: 6m38s on 182504e, of which the tests took 5m31s. kill-test ran at the same time on its own throwaway stack, so alone it is not slower than this.
- kill-test: 14m40s on 182504e, of which TestKill 13m00s. All 16 cases passed.

Evidence: #1 and #3 the logs of both runs; TestKill has no change other than its comment. #2 TestSelection and TestByHandIsNeverRequired in dev/affected, and make check-plan: RUN bugfix-test, MAYBE kill-test. make check WITH=kill-test was checked only by TestWith and the plan; kill-test itself ran as make kill-test.
make bugfix-test RUN=TestKill now runs no test and passes with the warning "no tests to run".

Merged as https://github.com/mstarch-dk/tada/pull/87.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
TestKill has its own target, make kill-test, and bugfix-test skips it. make check only recommends it, through the new field byHand in dev/affected, for the same files as bugfix-test. The READMEs say when to run it by hand. bugfix-test went from a median of 20m21s to 6m38s. Accepted risk: a broken recovery can reach main until somebody runs kill-test.
<!-- SECTION:FINAL_SUMMARY:END -->
