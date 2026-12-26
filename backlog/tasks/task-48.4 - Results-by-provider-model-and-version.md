---
id: TASK-48.4
title: Results by provider, model and version
status: Done
assignee: []
created_date: '2026-12-26T11:58:13Z'
updated_date: '2026-12-26T12:12:53Z'
field_updated_at:
  status: '2026-12-26T12:12:53.323Z'
  content: '2026-12-26T12:12:53.323Z'
labels:
  - phase-2
milestone: m-2
dependencies:
  - TASK-48.3
parent_task_id: TASK-48
priority: medium
type: feature
ordinal: 129000
workflow_history:
  - at: '2026-12-26T11:58:14Z'
    status: To Do
  - at: '2026-12-26T12:08:50Z'
    from: To Do
    status: In Progress
  - at: '2026-12-26T12:12:53Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
One provider serves several models, so a failure of the provider and the quality of a model must be visible apart. Two versions under one name are two models for whoever chooses.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The scoreboard has a row for each provider, model and version, and an item that failed with one version keeps that result when the next succeeds
- [x] #2 For each provider, and below it for each model and version: calls, failures, retries, time, share from the cache and cost
- [x] #3 tada models names the provider, the family and the data levels of each model
- [x] #4 The command and the page show it
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Each row of the scoreboard is a provider, model and version. If the version changes within a run, the last one of that role counts. An item that failed with one version and succeeded with the next keeps both results (TestTwoVersionsOfOneModel). Calls without a version, from before the column or while the catalog was not reachable, get their own row. The part Providers comes from model_calls, without fake, replay and calls that tada refused itself (TestProvidersAndVersions). Looked at the page Models with made-up data in a browser. OpenScale itself was not called: the route is closed until ADR-0048 is accepted.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
tada scoreboard, tada models and the page Models show results by provider, model and version, and how each provider answered. No real calls to OpenScale yet.
<!-- SECTION:FINAL_SUMMARY:END -->
