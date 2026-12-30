---
id: TASK-66
title: Keep the development machine from running out of disk space
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-30T18:45:13Z'
updated_date: '2026-12-30T18:57:26Z'
field_updated_at:
  content: '2026-12-30T18:57:26.207Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The disk of the development machine nearly filled up again; the Go build cache alone was about 200 GB. Go only deletes entries unused for 5 days and compiles tada again for every worktree; Docker and the kubelet derive their limits from the virtual disk of 1 TB, while C: has 952 GB in all. The disk file of WSL never shrinks by itself, so use must stay under a fixed size instead of being cleaned up afterwards.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Go and Docker build caches are kept under a fixed size, least recently used first, also while Go runs
- [x] #2 Old tada images and unused images in kind nodes go; volumes, containers and images of other projects never do
- [ ] #3 An hourly timer does it, installed and removed with one make target, and works without any worktree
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
<!-- SECTION:NOTES:END -->
