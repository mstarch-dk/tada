---
id: TASK-21.22
title: Failure classification v1
status: To Do
assignee: []
created_date: '2026-12-22T07:39:41Z'
labels:
  - phase-2
  - eval
milestone: m-2
dependencies: []
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 67220
workflow_history:
  - at: '2026-12-22T07:39:42Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Failed runs are only useful if somebody sees why they fail. Plan v3 section 9.1 has a starter taxonomy, from spec ambiguity to provider outage, and wants runs classified with help of a model and confirmed by a person on a sample. The ten pilot tasks of TASK-12.18 are the first data. It needs no other phase 2 task.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Tables failure_classes, with the starter taxonomy, and run_classifications exist
- [ ] #2 Fixed rules classify what they can, a model proposes the rest, and a person confirms a sample
- [ ] #3 tada failures shows counts by class and definition version
- [ ] #4 The runs of TASK-12.18 are classified
<!-- AC:END -->
