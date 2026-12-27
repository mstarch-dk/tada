---
id: TASK-54
title: 'Idle load: the local stacks are quiet when no test runs'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-27T21:29:08Z'
labels: []
dependencies: []
priority: high
type: chore
ordinal: 145000
workflow_history:
  - at: '2026-12-27T21:29:09Z'
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
With no test running, the local stacks use 1.2 of 16 cores and write 0.6 MB/s (measured 2026-12-27). About half is the kind cluster, which nobody uses most of the time. In compose, the query ListRunsWithoutClass reads 1.6 million rows a second, because it compares every failed run with every work item, and gets slower with each run, also in production. The short intervals that only end-to-end tests need are always on. After a restart of the machine, make kind-app fails because the image registry of the cluster is stopped.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The time of ListRunsWithoutClass no longer grows with runs times work items, and it finds the same runs
- [ ] #2 Both local stacks use the intervals of production, and the end-to-end suites set the short ones only while their tests run, also after a failure or Ctrl-C
- [ ] #3 make kind-stop stops the cluster and keeps its data, and every kind target starts a stopped cluster with its registries
- [ ] #4 A suite that started the stopped cluster stops it again
- [ ] #5 air looks at the files every 5 seconds
- [ ] #6 The idle load before and after is measured and in the documentation
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Query: look up the result only for failed runs without a class. 2. Intervals as variables in compose and in the chart, set by dev/e2e/run.sh and dev/kind/e2e.sh and set back at their end. 3. Start and stop of the cluster in dev/kind/lib.sh. 4. air. 5. Documentation, make check, measurement.
<!-- SECTION:PLAN:END -->
