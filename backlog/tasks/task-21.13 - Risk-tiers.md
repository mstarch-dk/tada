---
id: TASK-21.13
title: Risk tiers
status: To Do
assignee: []
created_date: '2026-12-22T07:39:36Z'
updated_date: '2026-12-23T20:38:50Z'
field_updated_at:
  content: '2026-12-23T20:38:50.958Z'
labels:
  - phase-2
  - gates
milestone: m-2
dependencies:
  - TASK-21.3
references:
  - plans/01-platform-plan-v3.md
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
parent_task_id: TASK-21
priority: low
type: feature
ordinal: 67130
workflow_history:
  - at: '2026-12-22T07:39:36Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Not every change needs the same attention. Plan v3 section 6.2 gives each change a tier from path and diff rules. ADR-0039 uses it to ask for more reviewers. ADR-0040 decides that a person always merges on GitHub, so no tier skips that; in auto there is no approval in tada that a tier could require.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each change gets a tier, docs/test-only, low, medium or high, from rules in a definition
- [ ] #2 The tier and the rule that set it are shown to the approver and on the pull request
- [ ] #3 A tier can require another reviewer and never takes a check away
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: no longer needed before 21.23. The criterion that no tier skips the approval of a person is dropped, because the mode decides about that.
<!-- SECTION:NOTES:END -->
