---
id: TASK-28
title: Archives from gitclone survive a slow reader
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T18:20:51Z'
updated_date: '2026-12-22T18:21:05Z'
field_updated_at:
  status: '2026-12-22T18:21:05.229Z'
  assignee: '2026-12-22T18:21:05.229Z'
  content: '2026-12-22T18:21:05.229Z'
labels: []
dependencies: []
priority: medium
type: bug
ordinal: 72000
workflow_history:
  - at: '2026-12-22T18:20:51Z'
    status: To Do
  - at: '2026-12-22T18:21:05Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
gitclone.Clone.stream gives git a WaitDelay of 5 s. Go counts it from the end of git, also while the reader of the archive has not started. A small archive fits in the pipe of the OS, so git ends at once, and a sandbox that needs more than 5 s to read gets a truncated tar ("Unexpected EOF in archive"). TASK-26 saw this once in tada eval check. The checkout for the reviewer (internal/review/run.go, fed by internal/evals/agent.go) reads the same way. internal/environment/readiness.go looks the same but is not affected: Source.run already leaves the delay out for archive.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 An archive is complete when its reader starts long after git ended
- [ ] #2 A cancelled context still ends git, and Archive returns the error of the context
- [ ] #3 A unit test fails without the fix
- [ ] #4 Every user of Archive, and read in internal/gates, is checked for the same limit
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Make the delay a field of Clone, as maxPack is, and write a test with a reader that starts after it
2. Leave the delay out for Archive only, as internal/environment/source.go does; its callers close their reader, which ends a blocked write
3. Test that a cancelled context ends git
4. make check, pull request
<!-- SECTION:PLAN:END -->
