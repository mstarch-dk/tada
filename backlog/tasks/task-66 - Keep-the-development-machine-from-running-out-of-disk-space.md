---
id: TASK-66
title: Keep the development machine from running out of disk space
status: Done
assignee:
  - '@claude'
created_date: '2026-12-30T18:45:13Z'
updated_date: '2026-12-30T19:46:12Z'
field_updated_at:
  content: '2026-12-30T19:46:12.486Z'
  status: '2026-12-30T19:46:12.486Z'
labels: []
dependencies: []
priority: high
type: chore
ordinal: 180000
workflow_history:
  - at: '2026-12-30T18:45:14Z'
    status: In Progress
  - at: '2026-12-30T18:57:26Z'
    checked: {ac: [1, 2, 4, 5, 6, 7]}
  - at: '2026-12-30T19:46:10Z'
    checked: {ac: [3]}
  - at: '2026-12-30T19:46:12Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The disk of the development machine nearly filled up again; the Go build cache alone was about 200 GB. Go only deletes entries unused for 5 days and compiles tada again for every worktree; Docker and the kubelet derive their limits from the virtual disk of 1 TB, while C: has 952 GB in all. The disk file of WSL never shrinks by itself, so use must stay under a fixed size instead of being cleaned up afterwards.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Go and Docker build caches are kept under a fixed size, least recently used first, also while Go runs
- [x] #2 Old tada images and unused images in kind nodes go; volumes, containers and images of other projects never do
- [x] #3 An hourly timer does it, installed and removed with one make target, and works without any worktree
- [x] #4 A check started with make cleans up first when under 50 GB is free, and stops when under 20 GB is left; not on CI
- [x] #5 make doctor warns on WSL2 when the timer is missing, stopped or an old copy
- [x] #6 What -trimpath saves between worktrees is measured, and it is used if it pays off
- [x] #7 The documents describe it
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. dev/disk with tests. 2. make targets, dev/checktimes, dev/doctor, documents. 3. Measure -trimpath in two worktrees. 4. make check, pull request. 5. After the merge: dry run, clean-up and timer on the machine; the owner shrinks the disk file.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Measured on 2026-12-30, two copies of one commit, go test -run '^$' ./... with an empty cache: without -trimpath 846 MB (124 s) and the second copy 286 MB more (23 s); with -trimpath 844 MB (125 s) and 1 MB more (1 s). So the Makefiles set GOFLAGS=-trimpath. Results of tests that open a file of the repository are not shared between worktrees, because Go keys those by the full path; checked with the tests that call git or scripts.

make check passed on 1f595f8, and make auth-test for -trimpath with -race and build tags. Criterion 3 stays open until make disk-timer has run on the development machine after the merge, with a real clean-up.

On the development machine, 2026-12-30: the first clean-up deleted 75 of 98 images of tada, and Docker's volumes went from 71 to 40 GB because the kind nodes dropped their unused images. The build cache of Docker went from 86 to 51 GB, not to 40, because it does not delete layers that images still use. All volumes are still there. The timer is active and its service passed when started by hand.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Build caches of Go and Docker stay at 40 GB, old images of tada and unused images in kind go, every hour with a systemd timer and before a check when space is low. Worktrees share what Go compiled, with -trimpath. Merged in #225.
<!-- SECTION:FINAL_SUMMARY:END -->
