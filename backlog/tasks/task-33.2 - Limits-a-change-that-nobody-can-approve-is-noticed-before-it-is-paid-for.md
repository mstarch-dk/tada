---
id: TASK-33.2
title: 'Limits: a change that nobody can approve is noticed before it is paid for'
status: To Do
assignee: []
created_date: '2026-12-23T18:39:34Z'
labels:
  - limits
  - pipeline
dependencies: []
references:
  - internal/gates/files.go
  - internal/promotion/evidence.go
  - internal/agentrunner/workspace.go
  - docs/adr/0026-limits-of-runs-from-the-baseline-and-three-stops.md
  - docs/limits/README.md
parent_task_id: TASK-33
priority: high
type: bug
ordinal: 104000
workflow_history:
  - at: '2026-12-23T18:39:34Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The gates let a change with 2000 files of up to 10 MiB through, but a person can only approve a diff of at most 1 MiB that is all text. The run, its gates and its review are paid for by then, and the agent is not told while it could still correct it. A change above 20 MiB is lost when it leaves the sandbox, although ADR-0026 says that the work stays. Entries in the map: gate-files, commit-file-size, approval-diff, patch.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A change that a person could not approve is refused by an early gate, with a text that tells the agent what is too large or not text, and the agent can try again
- [ ] #2 The gate and the approval use the same rule, and a test fails if they differ
- [ ] #3 It is decided and written down whether files that are not text, such as a small image, can be approved, and how the person sees them
- [ ] #4 A change that is too large to leave the sandbox is not lost without a trace: the work stays as ADR-0026 says, or the ADR is corrected with the reason
<!-- AC:END -->
