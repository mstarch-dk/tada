---
id: TASK-48.3
title: Record which version of a model answered each call
status: To Do
assignee: []
created_date: '2026-12-26T11:58:13Z'
labels:
  - phase-2
milestone: m-2
dependencies:
  - TASK-48.2
parent_task_id: TASK-48
priority: medium
type: feature
ordinal: 128000
workflow_history:
  - at: '2026-12-26T11:58:13Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An answer of OpenScale only repeats the name that was asked for. Its public catalog names the version in hugging_face_id, which its documentation does not promise.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 model_calls has the version for a provider that tells it, also for calls that failed
- [ ] #2 A catalog that is down or lacks the model stops no call
- [ ] #3 Without a key for a provider, its catalog is not asked
<!-- AC:END -->
