---
id: TASK-56
title: Knowledge that outlives a run (epic)
status: To Do
assignee: []
created_date: '2026-12-28T16:09:00Z'
updated_date: '2026-12-28T16:21:17Z'
field_updated_at:
  content: '2026-12-28T16:21:17.649Z'
labels:
  - epic
  - research
dependencies: []
references:
  - docs/research/agent-orchestration.md
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
priority: medium
type: feature
workflow_history:
  - at: '2026-12-28T16:20:54Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A later run should know what an earlier one learned, and no unread text of an agent may steer it. Epic A of docs/research/agent-orchestration.md, which has the evidence and how sure it is.

Today a closing note reaches later agents only after an approval in tada. A change that goes to GitHub without one keeps its note hidden for good, so unattended work collects no knowledge. A new run also learns nothing about earlier runs of its own item, not even why a person rejected the change.

Order:
- TASK-56.1 [Accept notes of merged changes] and TASK-56.3 [Why the last run failed] do not depend on each other. Each is useful alone.
- TASK-56.2 [Notes on the page Waiting for me] follows 56.1.
- TASK-56.4 [Measure whether it helps] decides whether to go on, and needs real runs.
- TASK-56.5 [Rules from repeated mistakes] comes last, and only if mistakes come back.

TASK-12.21 [First real bug fix] and TASK-21.24 [Security review of the pipeline] go first. The owner answers the two questions on 56.1 before it begins.

Not in this epic: a vector database, memory that agents write unread, and general notes about a repository.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each feature is a sub-task that is done, or declined with a reason
- [ ] #2 The owner's decision is recorded, and the ADR says what holds
- [ ] #3 Knowledge from a change that went out without an approval in tada reaches a later run, and only after a person accepted its text
<!-- AC:END -->
