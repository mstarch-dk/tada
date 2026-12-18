---
id: TASK-1.17
title: Study Optio (spike)
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T17:06:00Z'
labels:
  - research
  - runtime
milestone: m-0
dependencies:
  - TASK-1.6
references:
  - plans/02-landscape-review.md
parent_task_id: TASK-1
priority: medium
type: spike
ordinal: 18000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Optio is the closest open-source analogue (Kubernetes-native, issue to merged PR, PR follow-up loop, multiple agent CLIs). It is small enough to read fully and may supply patterns or components for the PR follow-up and pod lifecycle designs.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Time-box of one day is respected
- [x] #2 Optio is run locally or in kind against a fixture repo; the outcome is recorded
- [x] #3 docs/research/optio.md covers architecture, pod and worktree model, PR watch loop, agent adapters, licence, maintenance activity and bus factor, and what is reusable versus what to reimplement
- [x] #4 The same fit table used for OpenHands is completed
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Read Optio at v0.29.1 (b1e02ca): pod and worktree model, reconciler and PR watch loop, agent adapters, credentials, network policy, licence. Optio is now about 380,000 lines without tests, so read the core paths, not everything.
2. Take maintenance activity and bus factor from git history and the GitHub API.
3. Run Optio locally on its Docker runtime, in one container without internet, against go-stockroom, with a stand-in for GitHub and a scripted model. No real credentials. (Planned in kind; changed because a second cluster did not start at the machine's inotify limit.)
4. Write docs/research/optio.md with the same fit table as docs/research/openhands.md, and reusable versus reimplement.
Time-box: one day, 2026-12-18.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-18: Optio 0.29.1 run locally with its published images. The seeded bug went from issue to merged PR; the hidden reproduction test and all other tests pass on the merged branch. The model was a script with the known fix, so this tests the pipeline, not an agent. Tested: CI failure, change request, conflict, auto-merge, steering, two runs in one pod, SIGKILL of the API during a run. Records in docs/research/optio-run/. Time-box: started and finished 2026-12-18. Not run: Kubernetes and a real model. The test environment is removed.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
docs/research/optio.md answers what Optio is and what tada can take from it. Do not adopt it: it is a whole platform (MIT, about 380,000 lines) kept up by one person, and no part can be wrapped as an executor. Copy designs instead: the run protocol that lets an agent survive a server crash, and the PR rules as a pure function. Fit: yes for base-URL override and steering; partial for egress control, run-scoped credentials, manifest data and activity export.

For later tasks: runs that share a pod can read each other's credentials, so use one sandbox per run (TASK-1.18, TASK-1.29); Optio 0.29.1 loses change requests because it compares a status with a copy that another worker overwrites, so tada's PR follow-up must record handled events. Risk: Kubernetes behaviour is rated from the code, not from a run.
<!-- SECTION:FINAL_SUMMARY:END -->
