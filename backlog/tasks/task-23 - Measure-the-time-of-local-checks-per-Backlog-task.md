---
id: TASK-23
title: Measure the time of local checks, per Backlog task
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T15:04:50Z'
labels: []
dependencies: []
priority: medium
type: chore
ordinal: 70000
workflow_history:
  - at: '2026-12-22T15:04:50Z'
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Checks before a push still take much of the time of a session. make check prints how long each slow check took, but nothing keeps it, and suites that a session starts by hand are not measured at all. The owner wants data first, to decide later where finer-grained or faster tests help most.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each start of a quick check, a slow suite or make check through make, in any worktree, leaves one record with its Backlog task, branch, commit, result and duration
- [ ] #2 A check inside make check has a record of its own that names the make check it belongs to
- [ ] #3 A record splits its duration into waiting for a shared stack, Go tests by package and test, and the rest
- [ ] #4 make check-times shows the totals by Backlog task and by check, and the slowest tests, without counting a check twice
- [ ] #5 The recording never changes the result of a check
- [ ] #6 Unit tests fail when a slow make target is not measured
- [ ] #7 The runs in past session transcripts are imported once and marked as such
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. GNUmakefile sends the measured targets through dev/checktimes, which runs them with Makefile and appends a JSON line to the shared git directory. 2. dev/lock.sh prints how long it waited. 3. make check-times reports. 4. Import the transcripts with a script that is not committed. 5. Documents, make check.
<!-- SECTION:PLAN:END -->
