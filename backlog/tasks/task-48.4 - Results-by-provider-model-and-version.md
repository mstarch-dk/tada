---
id: TASK-48.4
title: Results by provider, model and version
status: To Do
assignee: []
created_date: '2026-12-26T11:58:13Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
One provider serves several models, so a failure of the provider and the quality of a model must be visible apart. Two versions under one name are two models for whoever chooses.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The scoreboard has a row for each provider, model and version, and an item that failed with one version keeps that result when the next succeeds
- [ ] #2 For each provider, and below it for each model and version: calls, failures, retries, time, share from the cache and cost
- [ ] #3 tada models names the provider, the family and the data levels of each model
- [ ] #4 The command and the page show it
<!-- AC:END -->
