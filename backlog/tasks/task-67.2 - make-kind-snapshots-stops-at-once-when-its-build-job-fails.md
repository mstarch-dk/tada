---
id: TASK-67.2
title: make kind-snapshots stops at once when its build job fails
status: Done
assignee:
  - '@claude'
created_date: '2026-12-31T09:21:29Z'
updated_date: '2026-12-31T11:47:05Z'
field_updated_at:
  status: '2026-12-31T11:47:05.596Z'
  assignee: '2026-12-31T09:40:12.048Z'
  content: '2026-12-31T10:55:47.123Z'
labels: []
dependencies: []
references:
  - dev/kind/snapshots.sh
  - dev/kind/e2e.sh
  - deploy/helm/tada/templates/env-builder.yaml
modified_files:
  - dev/kind/snapshots.sh
parent_task_id: TASK-67
priority: medium
type: bug
ordinal: 184000
workflow_history:
  - at: '2026-12-31T09:21:30Z'
    status: To Do
  - at: '2026-12-31T09:40:12Z'
    from: To Do
    status: In Progress
  - at: '2026-12-31T10:55:47Z'
    checked: {ac: [1, 2, 3, 4]}
  - at: '2026-12-31T11:47:05Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
`dev/kind/snapshots.sh` starts the job env-builder in the local cluster and waits for it. When the job fails, the script does not notice, and waits until its limit of about 30 minutes. `make kind-snapshots` and `make kind-e2e` both use it, and `kind-e2e` holds the lock of the cluster meanwhile, so other sessions wait too.

Seen on 2026-12-31 during TASK-63.5 [NuGet in the dependency gate]: the job failed after three seconds, because the cluster had newer toolchain settings than the branch could read.

Cause, from reading the script: it asks for the number of succeeded and failed pods as `succeeded/failed`. A job that runs gives `/`, one that succeeded `1/`, and one that failed `/1`. The loop goes on while the text starts with `/`, so a failure looks like a job that still runs. The chart has `backoffLimit: 0`, so a failed job is not tried again.

A job that reaches its own time limit is also a failure, and must end the wait too. The conditions Complete and Failed of a job say both. The end of the script already prints the log and an error, but reaches that only after the wait.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 When the job fails, the script ends with an error within 15 seconds and shows the log of the job
- [x] #2 The same holds for a job that reaches its own time limit, whose log can be gone
- [x] #3 A job that succeeds, and one that takes several minutes, work as before
- [x] #4 A test or a trial written into the task shows the failure and the success
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. dev/kind/snapshots.sh reads the conditions of the job that are true, instead of the numbers of pods. Complete is a success. Failed is a failure, and so is FailureTarget: since Kubernetes 1.31 a job that reaches its time limit gets that one at once, and Failed only when its pod has ended, which can take 30 seconds.
2. After a failure it prints the log if there is one, then the reason and the message of the condition, so that a time limit is named also when the log is gone.
3. The limit of the wait, the lock and the rest stay as they are. dev/kind/e2e.sh and the chart need no change: e2e.sh ends when the script fails.
4. Trial with the real script in a throwaway namespace of the cluster (DEPS_NAMESPACE), with a CronJob env-builder that fails, reaches its time limit, succeeds, and succeeds after some minutes. The times go into the notes.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Trial on 2026-12-31 with the real script, in throwaway namespaces of the kind cluster (Kubernetes 1.36.4), with a CronJob env-builder for each case:

- The job fails after 3 s of work: exit 1 after 11 s in all, with its log and "BackoffLimitExceeded".
- The job reaches a time limit of 20 s and ignores the stop signal: exit 1 after 21 s, so 1 s after the limit, with its log and "DeadlineExceeded". The job was FailureTarget then and not yet Failed, so waiting for Failed alone would have taken longer.
- The same with a pod that never started, limit 15 s: exit 1 after 15 s. There is no log, and the error says "DeadlineExceeded".
- The job succeeds after 3 s: exit 0 after 11 s, with its log.
- The job succeeds after 150 s: exit 0, see the time below.

e2e.sh and the chart needed no change. The wait still ends after 30 minutes, and says then that the job has not ended.

The job that succeeds after 150 s: exit 0 after 158 s, with its log. make kind-e2e, which uses the script on the real job, passed on 2026-12-31.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
make kind-snapshots and make kind-e2e now end within seconds when the job env-builder fails or reaches its time limit, with the log if there is one and the reason. They waited 30 minutes before. Trials of failure, time limit, no log, and quick and slow success are in the notes. Pull request mstarch-dk/tada#232.
<!-- SECTION:FINAL_SUMMARY:END -->
