---
id: TASK-25
title: Faster local image builds for the slow test suites
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T17:08:57Z'
updated_date: '2026-12-22T17:31:54Z'
field_updated_at:
  status: '2026-12-22T17:31:54.331Z'
  assignee: '2026-12-22T17:09:08.633Z'
  content: '2026-12-22T17:31:54.331Z'
labels: []
dependencies: []
documentation:
  - docs/supply-chain.md
modified_files:
  - deploy/Dockerfile
  - images/agent/Dockerfile
  - docs/supply-chain.md
priority: medium
type: chore
ordinal: 71000
workflow_history:
  - at: '2026-12-22T17:08:57Z'
    status: To Do
  - at: '2026-12-22T17:09:08Z'
    from: To Do
    status: In Progress
  - at: '2026-12-22T17:31:54Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5, 6]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The most expensive local suites (bugfix-test, dev-e2e, pilot-test, kind-e2e, gates-test) each start by building tada's own image, and some also the image of the agent. deploy/Dockerfile and images/agent/Dockerfile compile everything again, dependencies included, after any change of a Go file, because no Dockerfile keeps the build cache of Go. TASK-23 showed where the hours go, but not how much of them is image building.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Build times of both Dockerfiles are measured before and after, unchanged and after a one-line change in internal/
- [x] #2 A build after a small change of Go code compiles only what changed
- [x] #3 The programs in the images are identical with a full and with an empty cache, and make release-check passes
- [x] #4 Builds from several worktrees at once work
- [x] #5 No suite builds the same image twice without need, where avoiding it is simple
- [x] #6 The documents that describe the build are up to date
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Measure both Dockerfiles: unchanged, and after a one-line change in internal/. Stop if compiling is not a meaningful part.
2. Cache mounts for the build cache of Go (and modules or npm if that helps), with names of their own.
3. Look for second builds of one image within a suite.
4. Measure again, compare the programs with a full and an empty cache, test parallel builds.
5. Documents, make check, pull request.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Measured on 2026-12-22 on an idle machine (16 CPUs, WSL2), whole `docker build`, one-line change in internal/sandbox:

| Case | Before | After |
| --- | --- | --- |
| deploy/Dockerfile, unchanged | 0.8 s | 0.9 s |
| deploy/Dockerfile, after the change | 35.3 s (go build 31.5 s; 29-50 s in three earlier rounds) | 8.4 and 9.7 s (go build 4.4 and 4.8 s) |
| Target worker right after it | 1.4 s | 1.6 s |
| images/agent, unchanged | 1.0 s | 0.9 s |
| images/agent, after the change | 12.3 s (go build 9.5 s; 8-17 s in three earlier rounds) | 5.5 and 6.7 s (go build 2.2 and 2.6 s) |
| deploy/Dockerfile with an empty cache | - | 33.8 s |

No cache mount for modules or npm: go mod download takes 4.4 s and npm ci 6 s, and both are layers that Docker makes again only when their lock files change.

Same programs: the SHA-256 of all programs is equal with the shared cache, with an empty cache and with the old Dockerfile. Six builds at once, both Dockerfiles from three different trees, took 18 s and gave the right programs.

Second builds: every repeated build of an image within a suite (dev-snapshot and e2e/run.sh, with-mirror.sh in environment-test, the target worker in kind/app.sh) finds all layers and takes about 1 s. TestEval and snapshot.sh already get the image from the suite. So no script was changed.

Checks on 4ff78b0: make check passed (agentrun-test and environment-test were required), SANDBOX_RUNTIME=runsc make agentrun-test passed, make release-check passed on the commit before the merge of main. Not run: dev-e2e, kind-e2e, gates-test and pilot-test, because the programs in the images are byte for byte the same.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
deploy/Dockerfile and images/agent/Dockerfile keep the build cache of Go in a cache mount, tada-go-build. A build after a one-line change takes 8-10 s instead of 35 s, and 5-7 s instead of 12 s for the agent. The programs do not change. An unchanged build still takes about 1 s, so a suite only saves time on its first build after a change.
<!-- SECTION:FINAL_SUMMARY:END -->
