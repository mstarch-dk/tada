---
id: TASK-48.3
title: Record which version of a model answered each call
status: Done
assignee: []
created_date: '2026-12-26T11:58:13Z'
updated_date: '2026-12-26T12:07:44Z'
field_updated_at:
  status: '2026-12-26T12:07:44.567Z'
  content: '2026-12-26T12:07:44.567Z'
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
  - at: '2026-12-26T12:06:08Z'
    from: To Do
    status: In Progress
  - at: '2026-12-26T12:06:45Z'
    checked: {ac: [1, 2, 3]}
  - at: '2026-12-26T12:07:44Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An answer of OpenScale only repeats the name that was asked for. Its public catalog names the version in hugging_face_id, which its documentation does not promise.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 model_calls has the version for a provider that tells it, also for calls that failed
- [x] #2 A catalog that is down or lacks the model stops no call
- [x] #3 Without a key for a provider, its catalog is not asked
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
A goroutine reads the catalog every 10 minutes, and decide only takes what is known, because it holds the lock on the run. No setting for the interval: nobody needs another one yet.

Seen met: #1 TestVersions, TestPostgresVersion. #2 TestVersions. #3 TestVersionsWithoutKey. The real list was read once by hand on 2026-12-26, and had deepseek-ai/DeepSeek-V4.1-Flash-1214.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
model_calls.model_version has the version that the public list of the provider names, also for calls that failed or were refused. Only OpenScale has such a list. Tested with stand-ins and a real Postgres.
<!-- SECTION:FINAL_SUMMARY:END -->
