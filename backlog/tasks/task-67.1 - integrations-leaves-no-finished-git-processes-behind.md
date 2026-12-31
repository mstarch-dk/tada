---
id: TASK-67.1
title: integrations leaves no finished git processes behind
status: To Do
assignee: []
created_date: '2026-12-31T07:47:07Z'
updated_date: '2026-12-31T07:51:00Z'
field_updated_at:
  content: '2026-12-31T07:51:00.064Z'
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

Cause, repeated in throwaway containers: every `git fetch` over HTTP that fails with "repository not found" leaves one process behind. `git` ends without waiting for its helper process, the helper passes to the first process of the container, and that one does not collect it. Five failed fetches left 5 with git 2.54.1 and with 2.56.1; five successful ones left none; five failed ones in a container with an init process (`docker run --init`) left none. In compose the fetches fail all the time, because the stand-in for GitHub does not have the repository mstarch-dk/tada. Not checked: that the zombies in kind come from the same failure, and whether other errors of git do the same.

Pilot, checked on 2026-12-31, reading only: no zombies on either server. integrations had run for 5 hours, with much git work and no failed fetch in its log. The weakness is there too: its image has the same git 2.54.1, integrations is the first process, and in `deploy/pilot/platform/compose.yaml` only orchestrator-worker has `init: true`. It would show when a repository is deleted or renamed, or when the GitHub App loses access to it. The container may have 9273 processes, and it was restarted at 02:30 on both of the last two nights, which clears them.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The cause is found and written into the task: which git processes stay behind, and why nobody collects them
- [ ] #2 After 30 minutes of normal work, integrations has no lasting git zombies in compose and in kind
- [ ] #3 It is checked whether the pilot and the Helm chart have the same fault, also for the other services that run git, and it is repaired where it exists
- [ ] #4 A test or check fails when finished git processes stay behind again
<!-- AC:END -->
