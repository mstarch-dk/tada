---
id: TASK-67.3
title: A snapshot is found while another build replaces it
status: Done
assignee:
  - '@claude'
created_date: '2026-12-31T13:43:53Z'
updated_date: '2026-12-31T14:30:41Z'
field_updated_at:
  status: '2026-12-31T14:30:41.694Z'
  assignee: '2026-12-31T13:43:56.736Z'
  content: '2026-12-31T14:30:41.694Z'
labels: []
dependencies: []
references:
  - internal/environment/image.go
  - internal/pipeline/wait.go
modified_files:
  - internal/environment/image.go
  - internal/environment/image_test.go
  - internal/environment/environment_test.go
  - internal/environment/README.md
parent_task_id: TASK-67
priority: medium
type: bug
ordinal: 186000
workflow_history:
  - at: '2026-12-31T13:43:54Z'
    status: To Do
  - at: '2026-12-31T13:43:56Z'
    from: To Do
    status: In Progress
  - at: '2026-12-31T14:30:41Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4, 5]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
While `docker build --tag` moves a tag to a new image, neither image has the tag for a moment, and `docker image ls` hides images without one. Images.Latest in internal/environment/image.go then finds nothing and returns ErrNoSnapshot, and a run stops for a person with "the environment ... has no snapshot; env-builder makes one", although nothing is wrong.

It happened on 2026-12-31 in TestPauses of cmd/orchestrator-worker, while mstarch-dk/tada#234 was checked: one of two runs that resumed in the same second was told that go-stockroom has no snapshot, in the second in which another build made that image. All worktrees of the development machine share one Docker, so test suites that run at the same time meet it. On a server it can happen when a person builds a snapshot while runs work.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Images.Latest finds a snapshot while another build moves its tag, and does not fall back to that of an older commit
- [x] #2 Images.At finds a snapshot while another build moves its tag
- [x] #3 A snapshot that was withdrawn, or never built, still gives ErrNoSnapshot
- [x] #4 It is checked whether Registry.Latest has the same fault
- [x] #5 A test fails without the repair
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Latest also lists the images without a tag (--all), which keep their label. If one of them is newer than the newest with a tag, a build may be moving the tag: look again, for up to 2 seconds. Otherwise answer at once, as before.
2. At asks for one tag, so it cannot see this. It looks again for the same time before it says that there is none. Only evaluations use it.
3. An image without a tag is never the answer: after a withdrawal that would bring back a replaced one.
4. Tests: a unit test with a stand-in for docker, which CI runs, and one in environment-test that looks while real builds move a tag.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Measured on 2026-12-31 with Docker 29.9.2 and a tag and label of its own: in 30 moves the tag was gone for 32 to 61 ms. Of 164 looks during 40 builds, 5 by label and 9 by tag found nothing, so Images.At has the same fault. With --all the label always found an image. If a snapshot of an older commit exists, Latest silently returns that one meanwhile.

Registry.Latest does not have the fault, from reading the code: it asks for the manifest of one tag, and a Publisher replaces that tag with one PUT, after everything else is in the registry. Nothing takes the tag away first.

TestSnapshotWhileItsTagMoves and TestLatestWhileItIsReplaced failed without the repair: 3 of the 8 cases with the stand-in, and 15 failed looks during 40 real builds. With it both pass. A withdrawn snapshot, or one of an older commit after a withdrawal, now takes two seconds longer to answer; a normal look takes no longer.

make check passed on 09b68b43 with dev-e2e, gates-test and environment-test.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Images.Latest and Images.At look again for up to two seconds when a build may be moving the tag of a snapshot, so a run no longer stops with "has no snapshot" in that moment. A withdrawn snapshot still gives ErrNoSnapshot. Registry.Latest does not have the fault. TestSnapshotWhileItsTagMoves and TestLatestWhileItIsReplaced fail without the repair. Pull request mstarch-dk/tada#238.
<!-- SECTION:FINAL_SUMMARY:END -->
