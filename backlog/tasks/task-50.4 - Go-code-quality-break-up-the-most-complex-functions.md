---
id: TASK-50.4
title: 'Go code quality: break up the most complex functions'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-26T17:52:39Z'
updated_date: '2026-12-26T18:53:51Z'
field_updated_at:
  status: '2026-12-26T18:53:51.968Z'
  assignee: '2026-12-26T18:35:58.718Z'
  content: '2026-12-26T18:53:51.968Z'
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
  - at: '2026-12-26T18:35:58Z'
    from: To Do
    status: In Progress
    checked: {ac: [1, 2, 3]}
  - at: '2026-12-26T18:53:51Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
links in promotion has a cognitive complexity of 134, API.decide 68 and gates.NewPlan 55, and backlog/rework.go is a file of 1,200 lines. They are hard to review, and approvals depend on two of them.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 links, API.decide and NewPlan consist of functions that each do one thing
- [x] #2 rework.go is split into files by subject, in the same package
- [x] #3 No expected value in an existing test changed
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Done before 50.3, because 50.3 runs the slow suites and the owner tests once after the refactoring. links is in links.go now; the old and the new version gave the same result for 300,000 random histories (the comparison is not in the repository). decide has possible, approve, store, withdraw and write, all in the same transaction; TestPossible is new. NewPlan has define, needed and checksOf, with four new cases in TestPlan. The code of rework.go only moved. Cognitive complexity: links 134 and NewPlan 55 to under 15, decide 68 to 22.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Merged as pull request 166. The slow suites are owed to the consolidated test of TASK-50.
<!-- SECTION:FINAL_SUMMARY:END -->
