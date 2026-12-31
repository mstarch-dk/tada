---
id: TASK-67.2
title: make kind-snapshots stops at once when its build job fails
status: To Do
assignee: []
created_date: '2026-12-31T09:21:29Z'
labels: []
dependencies: []
references:
  - dev/kind/snapshots.sh
  - dev/kind/e2e.sh
  - deploy/helm/tada/templates/env-builder.yaml
parent_task_id: TASK-67
priority: medium
type: bug
ordinal: 184000
workflow_history:
  - at: '2026-12-31T09:21:30Z'
    status: To Do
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
- [ ] #1 When the job fails, the script ends with an error within 15 seconds and shows the log of the job
- [ ] #2 The same holds for a job that reaches its own time limit, whose log can be gone
- [ ] #3 A job that succeeds, and one that takes several minutes, work as before
- [ ] #4 A test or a trial written into the task shows the failure and the success
<!-- AC:END -->
