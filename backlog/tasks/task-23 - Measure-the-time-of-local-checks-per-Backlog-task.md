---
id: TASK-23
title: Measure the time of local checks, per Backlog task
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T15:04:50Z'
updated_date: '2026-12-22T15:25:17Z'
field_updated_at:
  status: '2026-12-22T15:25:17.774Z'
  content: '2026-12-22T15:25:17.774Z'
labels: []
dependencies: []
priority: medium
type: chore
ordinal: 70000
workflow_history:
  - at: '2026-12-22T15:04:50Z'
    status: In Progress
  - at: '2026-12-22T15:25:17Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5, 6, 7]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Checks before a push still take much of the time of a session. make check prints how long each slow check took, but nothing keeps it, and suites that a session starts by hand are not measured at all. The owner wants data first, to decide later where finer-grained or faster tests help most.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Each start of a quick check, a slow suite or make check through make, in any worktree, leaves one record with its Backlog task, branch, commit, result and duration
- [x] #2 A check inside make check has a record of its own that names the make check it belongs to
- [x] #3 A record splits its duration into waiting for a shared stack, Go tests by package and test, and the rest
- [x] #4 make check-times shows the totals by Backlog task and by check, and the slowest tests, without counting a check twice
- [x] #5 The recording never changes the result of a check
- [x] #6 Unit tests fail when a slow make target is not measured
- [x] #7 The runs in past session transcripts are imported once and marked as such
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. GNUmakefile sends the measured targets through dev/checktimes, which runs them with Makefile and appends a JSON line to the shared git directory. 2. dev/lock.sh prints how long it waited. 3. make check-times reports. 4. Import the transcripts with a script that is not committed. 5. Documents, make check.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-22: make check on dc605b2 passed in 14 min 2 s. Its records: the quick checks 42 s, dev-e2e 13 min 19 s, of which 4 min 5 s waiting for the compose stack, 4 min 54 s Go tests and 4 min 20 s for the rest. Also tried by hand: a check that fails, one that is interrupted, a variable passed on, a wait for a lock, CI, and a place for the record that cannot be written. The import took 406 runs, 31 hours together, from 129 transcripts of 2026-12-18 to 2026-12-22. It is a lower bound for runs by hand.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
GNUmakefile sends every check through dev/checktimes, which records its task, branch, result, waiting, Go tests and steps in the git directory that all worktrees share. make check-times adds them up. The recipes in the Makefile did not change. A failed record never changes the result of a check. Not measured: go test without make, and checks that are killed with SIGKILL.
<!-- SECTION:FINAL_SUMMARY:END -->
