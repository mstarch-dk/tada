---
id: TASK-67.1
title: integrations leaves no finished git processes behind
status: Done
assignee:
  - '@claude'
created_date: '2026-12-31T07:47:07Z'
updated_date: '2026-12-31T11:47:03Z'
field_updated_at:
  status: '2026-12-31T11:47:03.206Z'
  assignee: '2026-12-31T09:42:44.596Z'
  content: '2026-12-31T11:35:07.911Z'
labels: []
dependencies: []
references:
  - deploy/Dockerfile
  - dev/live/compose.Dockerfile
  - deploy/pilot/platform/compose.yaml
  - internal/gitclone/gitclone.go
modified_files:
  - deploy/Dockerfile
  - deploy/pilot/platform/compose.yaml
  - dev/compose/compose.yaml
  - dev/e2e/processes_test.go
parent_task_id: TASK-67
priority: medium
type: bug
ordinal: 183000
workflow_history:
  - at: '2026-12-31T07:47:08Z'
    status: To Do
  - at: '2026-12-31T09:42:44Z'
    from: To Do
    status: In Progress
  - at: '2026-12-31T11:35:07Z'
    checked: {ac: [1, 2, 3, 4]}
  - at: '2026-12-31T11:47:03Z'
    from: In Progress
    status: Done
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
- [x] #1 The cause is found and written into the task: which git processes stay behind, and why nobody collects them
- [x] #2 After 30 minutes of normal work, integrations has no lasting git zombies in compose and in kind
- [x] #3 It is checked whether the pilot and the Helm chart have the same fault, also for the other services that run git, and it is repaired where it exists
- [x] #4 A test or check fails when finished git processes stay behind again
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. The first process of each long-running container with git becomes an init process, which collects finished processes. No change in Go: a service that collects all children itself would take the results from os/exec.
2. Compose, local and pilot: init: true, which Docker has built in. Locally for all services that air runs (x-service), on the pilot for integrations, next to orchestrator-worker, which has it.
3. Kubernetes has no such setting: tini goes into the image worker of deploy/Dockerfile, and the chart starts integrations and orchestrator-worker with it. env-builder stays as it is.
4. Checks: a test in dev/e2e lets git fail in both services, in compose and in kind, and fails when a finished process stays. The same check in the rehearsal of the pilot. And two that need no containers: deploy/helm/lint.sh for the chart, and deploy/pilot/pilot_test.go for each service with the image with git.
5. See the test fail without the repair, then 30 minutes of normal work in compose and in kind.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Cause, repeated on 2026-12-31 in throwaway containers whose first process collects nothing (git 2.54.1, with the git settings of internal/gitclone, five tries of each): every git command over HTTP that fails leaves one finished git process behind, whatever the reason. Repository not found, connection refused, unknown host, refused login, missing branch, and a push to a repository that does not exist: 5 of 5 each. A git that is killed leaves one too. A successful fetch leaves none, but only because gitclone switches off maintenance.auto: with the defaults of git it leaves one as well. git ends without waiting for its helper git-remote-http, and the helper passes to the first process of the container. With an init process (docker run --init) all of these leave none.

A missing branch is normal in tada (ErrNoBranch), so the fault does not need a deleted repository.

Who runs git: only integrations, orchestrator-worker and env-builder have git in their image. The image of the other services has no git and no shell. Sandboxes have tini already. env-builder is a job: its processes end with its pod.

kind, 2026-12-31: the same fault, with another failure. Each minute integrations fetches the branch candidate (internal/promotion/row.go) of its three repositories. The branch does not exist there, which is normal and not logged, and each time one process stays: 3 zombies became 6 in one minute, and 9 after 3.4 minutes. So an installation gets them without any fault, for each repository without the branch candidate. In compose the missing repositories come on top.

TestNoFinishedProcessesStay failed on the compose stack without the repair, for integrations and for orchestrator-worker.

Verified on 2026-12-31:

- kind: 31 minutes after the end of kind-e2e, 64 looks at integrations and orchestrator-worker, always 0 zombies. The same containers all the time, first process tini, and about 1800 new processes in integrations meanwhile. Without the repair it was 3 more each minute.
- TestNoFinishedProcessesStay passes in compose and in kind. It failed in compose before the repair.
- The rehearsal of the pilot passed, with the new check for both services. Nothing is deployed to the servers: the repair reaches them with the next pilot deploy.

Scope: the other services of tada have no git in their image. env-builder has it, but is a job, whose processes end with its pod. Locally init: true covers all services that air runs.

Compose: 31 minutes after make dev-e2e, 64 looks at both services, always 0 zombies, in the same containers with docker-init as the first process. 87 git commands failed in the log of integrations meanwhile. A first try ended after 14 minutes, also with 0, because another session started its own version on the shared stack; that one, without the repair, had 126 within minutes.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Every git command over HTTP that fails leaves a finished process to the first process of the container, and that one now collects it: init: true in compose, local and on the pilot, and tini in the image with git for Kubernetes. No zombies in 31 minutes in compose and in kind. TestNoFinishedProcessesStay, the rehearsal of the pilot, helm-lint and a unit test fail when it comes back. The servers of the pilot get it with the next deploy. Pull request mstarch-dk/tada#232.
<!-- SECTION:FINAL_SUMMARY:END -->
