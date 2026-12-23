---
id: TASK-30
title: Unattended work with modes (epic)
status: To Do
assignee: []
created_date: '2026-12-22T21:07:51Z'
updated_date: '2026-12-23T20:45:06Z'
field_updated_at:
  content: '2026-12-23T20:45:06.240Z'
labels:
  - pipeline
  - git-layer
dependencies: []
references:
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
  - docs/user-stories.md
priority: high
type: feature
ordinal: 85000
workflow_history:
  - at: '2026-12-22T21:07:51Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A night of work gives at most one pull request today, and only after an approval in tada. ADR-0040 decides that a person releases items with a mode (auto, plan or manual) and merges on GitHub, and that tada waits in between only where the mode says so. The release itself is TASK-29.6, the general pipeline TASK-21.23. The way with an approval in tada stays as the mode manual.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Ten released items on a product run through one night in auto without a person acting; each ends as a pull request, a draft or a stated reason
- [ ] #2 One item each goes through plan and manual, and waits exactly where ADR-0040 says
- [ ] #3 tada merges nothing in any mode, shown against the rules on GitHub
- [ ] #4 The owner merges the results of a night in one sitting, and the time it took is recorded
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: 12.18 [Pilot: ten tasks] is cancelled by the owner. This epic no longer waits for it.
<!-- SECTION:NOTES:END -->
