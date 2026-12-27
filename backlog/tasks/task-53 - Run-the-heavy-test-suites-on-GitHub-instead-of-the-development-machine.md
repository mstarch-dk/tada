---
id: TASK-53
title: Run the heavy test suites on GitHub instead of the development machine
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-27T19:30:23Z'
labels: []
dependencies: []
references:
  - .github/workflows/e2e.yml
  - docs/checks.md
priority: medium
type: chore
ordinal: 144000
workflow_history:
  - at: '2026-12-27T19:30:23Z'
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The heavy suites load the development machine (load average 20 on 16 threads, two suites at a time, more than 110 hours recorded from 18 to 27 December 2026). GitHub runners are free for this repository since it is public; CI was cut down on 2026-12-18, when minutes counted. The sandbox server of the pilot was considered and rejected: only sandbox-test fits there, about 1 % of the time; it has no internet by design, tests would need its whole Docker (ADR-0005), and they would compete with real runs for memory. TASK-52 makes the local checks themselves faster and also changes dev/affected.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each heavy suite ran once on a standard GitHub runner, and its result, time and free disk space are recorded in this task
- [ ] #2 e2e.yml starts only by hand, takes a list of suites, refuses a name that is not on its list, and has no secret and only the right to read
- [ ] #3 The owner has decided from the measured times which suites may run on GitHub
- [ ] #4 One command starts the suites that a branch needs on GitHub, and make check then skips those that passed for that commit
- [ ] #5 A failed or cancelled run, another commit, a commit that is not pushed or a changed working tree is never recorded as passed
- [ ] #6 The documents say when to use which command
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Trial: the input suites in .github/workflows/e2e.yml, and one run of each heavy suite. 2. Decision of the owner on the suites. 3. The command remote in dev/affected and make check-remote, after TASK-52 part 2 or agreed with it. 4. Documents.
<!-- SECTION:PLAN:END -->
