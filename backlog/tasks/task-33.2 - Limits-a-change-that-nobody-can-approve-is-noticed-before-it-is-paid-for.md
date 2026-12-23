---
id: TASK-33.2
title: 'Limits: a change that nobody can approve is noticed before it is paid for'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-23T18:39:34Z'
updated_date: '2026-12-23T21:48:09Z'
field_updated_at:
  status: '2026-12-23T21:48:09.990Z'
  assignee: '2026-12-23T20:47:45.373Z'
  content: '2026-12-23T21:48:09.990Z'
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
  - >-
    docs/adr/0042-a-person-can-approve-any-file-and-confirms-what-the-page-did-not-show.md
parent_task_id: TASK-33
priority: high
type: bug
ordinal: 104000
workflow_history:
  - at: '2026-12-23T18:39:34Z'
    status: To Do
  - at: '2026-12-23T20:47:45Z'
    from: To Do
    status: In Progress
  - at: '2026-12-23T21:48:09Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The gates let a change with 2000 files of up to 10 MiB through, but a person can only approve a diff of at most 1 MiB that is all text. The run, its gates and its review are paid for by then, and the agent is not told while it could still correct it. A change above 20 MiB is lost when it leaves the sandbox, although ADR-0026 says that the work stays. Entries in the map: gate-files, commit-file-size, approval-diff, patch.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A change that a person could not approve is refused by an early gate, with a text that tells the agent what is too large or not text, and the agent can try again
- [x] #2 The gate and the approval use the same rule, and a test fails if they differ
- [x] #3 It is decided and written down whether files that are not text, such as a small image, can be approved, and how the person sees them
- [x] #4 A change that is too large to leave the sandbox is not lost without a trace: the work stays as ADR-0026 says, or the ADR is corrected with the reason
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. One package for the size limits, used by the commit and the gate
2. Keep the rest of a patch that is too large for the sandbox
3. Evidence per file, confirmation in the approval, download with the command line
4. ADR-0042, map of limits, threat model, diagrams
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
ADR-0042 has the decision: any type of file can be approved, and the approver confirms what was not shown. The owner asked for a general rule instead of one for images.

Left as it is: above 20 MB the run ends without another try, because the sandbox is gone and the patch is not the whole work. Not measured: the secret scan on files that are not text.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The commit and the gate changed_files share one size rule (internal/changelimits) and tell the agent, who can try again. The approval refuses no change for its size or type: the person sees each file that is not shown, can save it with tada file, and confirms the number (ADR-0042). TestDescribe proves that what passes the rule can be approved. A patch above 20 MB keeps all but its largest files, and names them; ADR-0026 has a note. Verified with make check on 5709c81 and agentrun-test under gVisor. Skipped: kill-test, because the workflow is unchanged.
<!-- SECTION:FINAL_SUMMARY:END -->
