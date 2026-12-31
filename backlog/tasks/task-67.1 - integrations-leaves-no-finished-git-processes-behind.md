---
id: TASK-67.1
title: integrations leaves no finished git processes behind
status: To Do
assignee: []
created_date: '2026-12-31T07:47:07Z'
labels: []
dependencies: []
references:
  - deploy/Dockerfile
  - dev/live/compose.Dockerfile
  - deploy/pilot/platform/compose.yaml
  - internal/gitclone/gitclone.go
parent_task_id: TASK-67
priority: medium
type: bug
ordinal: 183000
workflow_history:
  - at: '2026-12-31T07:47:08Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Finished `git` processes stay behind as zombies (state Z) in the container of integrations. They use no CPU or memory worth naming, but each holds a process ID, so a service that runs for long can reach a limit on processes and then start no `git` any more.

Measured on 2026-12-31 on the development machine:

- Compose: 114 after 20 minutes, 126 after 22 minutes. Their parent is `air`, the first process of the container.
- kind: 11 after 24 seconds, 62 after 2.5 minutes. Their parent is integrations itself, the first process of its container.

Likely cause, not checked: `git` starts helper processes that outlive it. They pass to the first process of the container, and neither `air` nor integrations collects them. `internal/gitclone` already turns off the background work of `git` (`gc.auto`, `maintenance.auto`), so it is open which helpers these are.

This may not be limited to development: in kind the service runs without `air`, and in `deploy/pilot/platform/compose.yaml` orchestrator-worker has `init: true`, but integrations does not. The pilot was not looked at.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The cause is found and written into the task: which git processes stay behind, and why nobody collects them
- [ ] #2 After 30 minutes of normal work, integrations has no lasting git zombies in compose and in kind
- [ ] #3 It is checked whether the pilot and the Helm chart have the same fault, also for the other services that run git, and it is repaired where it exists
- [ ] #4 A test or check fails when finished git processes stay behind again
<!-- AC:END -->
