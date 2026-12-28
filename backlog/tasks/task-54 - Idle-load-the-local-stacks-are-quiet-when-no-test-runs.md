---
id: TASK-54
title: 'Idle load: the local stacks are quiet when no test runs'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-27T21:29:08Z'
updated_date: '2026-12-28T08:15:56Z'
field_updated_at:
  content: '2026-12-28T08:15:56.365Z'
  status: '2026-12-28T08:15:56.365Z'
labels: []
dependencies: []
priority: high
type: chore
ordinal: 145000
workflow_history:
  - at: '2026-12-27T21:29:09Z'
    status: In Progress
  - at: '2026-12-28T08:11:15Z'
    checked: {ac: [1, 2, 3, 4, 5, 6]}
  - at: '2026-12-28T08:15:56Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
With no test running, the local stacks use 1.2 of 16 cores and write 0.6 MB/s (measured 2026-12-27). About half is the kind cluster, which nobody uses most of the time. In compose, the query ListRunsWithoutClass reads 1.6 million rows a second, because it compares every failed run with every work item, and gets slower with each run, also in production. The short intervals that only end-to-end tests need are always on. After a restart of the machine, make kind-app fails because the image registry of the cluster is stopped.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The time of ListRunsWithoutClass no longer grows with runs times work items, and it finds the same runs
- [x] #2 Both local stacks use the intervals of production, and the end-to-end suites set the short ones only while their tests run, also after a failure or Ctrl-C
- [x] #3 make kind-stop stops the cluster and keeps its data, and every kind target starts a stopped cluster with its registries
- [x] #4 A suite that started the stopped cluster stops it again
- [x] #5 air looks at the files every 5 seconds
- [x] #6 The idle load before and after is measured and in the documentation
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Query: look up the result only for failed runs without a class. 2. Intervals as variables in compose and in the chart, set by dev/e2e/run.sh and dev/kind/e2e.sh and set back at their end. 3. Start and stop of the cluster in dev/kind/lib.sh. 4. air. 5. Documentation, make check, measurement.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
make check passed at 7a8ef906: dev-e2e, kind-e2e with the protected paths, kind-sandbox-test; failures-test passed too. The query: 430 ms before, 8 ms after, the same 7 failed runs in the local data. Idle: 1.21 cores before, 0.37 after. Seen by hand: a cluster stopped with its registry starts, a failed suite and Ctrl-C stop it again, two suites at the same time do not stop it under each other. A cluster from before TASK-42 has no encryption until make kind-up.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Merged with pull request 187. Without tests, the local stacks use 0.37 of 16 cores instead of 1.21, and write 92 KB/s instead of 583. ListRunsWithoutClass reads the result by key, the short intervals are on only while end-to-end tests run, and the kind cluster runs only when needed. Not seen: that Ctrl-C during the end-to-end tests sets the short intervals back.
<!-- SECTION:FINAL_SUMMARY:END -->
