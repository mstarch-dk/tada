---
id: TASK-50.4
title: 'Go code quality: break up the most complex functions'
status: To Do
assignee: []
created_date: '2026-12-26T17:52:39Z'
labels:
  - go
dependencies:
  - TASK-50.3
parent_task_id: TASK-50
priority: low
type: chore
ordinal: 140000
workflow_history:
  - at: '2026-12-26T17:52:40Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
links in promotion has a cognitive complexity of 134, API.decide 68 and gates.NewPlan 55, and backlog/rework.go is a file of 1,200 lines. They are hard to review, and approvals depend on two of them.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 links, API.decide and NewPlan consist of functions that each do one thing
- [ ] #2 rework.go is split into files by subject, in the same package
- [ ] #3 No expected value in an existing test changed
<!-- AC:END -->
