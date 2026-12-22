---
id: TASK-29.8
title: 'Backlog: closing notes and follow-ups from agents'
status: To Do
assignee: []
created_date: '2026-12-22T20:42:42Z'
labels:
  - backlog
  - pipeline
dependencies:
  - TASK-29.7
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
parent_task_id: TASK-29
priority: medium
type: feature
ordinal: 81000
workflow_history:
  - at: '2026-12-22T20:42:42Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
What an agent learns is lost when its run ends, and work that it notices is at best a sentence in its last message. Later agents need the first, the product owner the second. A note is a kind of memory, so it can be poisoned (T25).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A run ends with a note: what was done, what was decided and why, and what was not checked
- [ ] #2 The approver sees the note with the change, and other agents only after the approval
- [ ] #3 A proposed follow-up is a draft with the relation discovered from; a run can make at most five
- [ ] #4 Likely duplicates of a draft are shown
- [ ] #5 An agent can change no other item
<!-- AC:END -->
