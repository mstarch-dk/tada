---
id: TASK-30.4
title: Modes auto, plan and manual, and the page Waiting for me
status: To Do
assignee: []
created_date: '2026-12-22T21:07:52Z'
updated_date: '2026-12-25T11:36:24Z'
field_updated_at:
  content: '2026-12-25T11:36:24.157Z'
labels:
  - pipeline
  - ui
dependencies:
  - TASK-29.6
  - TASK-21.15
  - TASK-21.20
  - TASK-30.2
references:
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
parent_task_id: TASK-30
priority: high
type: feature
ordinal: 89000
workflow_history:
  - at: '2026-12-22T21:07:53Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The operator decides per item how much tada involves them. The mode says where the one pipeline waits, and never which checks apply. The interaction happens on the item until there is a pull request, and on the pull request afterwards.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The release sets the mode for one item, many or an epic, with a default per repository
- [ ] #2 In plan and manual the run waits after the plan without a sandbox or a place among the runs, and goes on with the plan and the answers
- [ ] #3 The mode can change during a run and counts from the next waiting point; only a person changes it towards fewer stops
- [ ] #4 One page lists plans, questions and changes that wait; a person answers, corrects, says go and changes the mode there
- [ ] #5 An assistant can read the thread of an item and write an answer, and cannot say go
- [ ] #6 The same change passes the same gates in all three modes, shown in a test
- [ ] #7 The page shows quick decisions (requests, questions, plans, changes) apart from items for a person
- [ ] #8 For a request, the page says in the words of tada what a yes does, and shows the text of an agent as such
- [ ] #9 A question of a run is answered on this page, with the plan and the item next to it
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: the answers to questions of a run came from 21.21 [UI for intake], which is archived.

2026-12-25, from 21.16 [Acceptance traceability]: give the mode of a run to the approval in Change.mode (internal/promotion/criteria.go), which says manual for every change today. toConfirm and the text on the pull request follow it already for auto and plan.
<!-- SECTION:NOTES:END -->
