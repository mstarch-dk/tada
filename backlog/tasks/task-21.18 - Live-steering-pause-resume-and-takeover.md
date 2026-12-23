---
id: TASK-21.18
title: 'Live steering: pause, resume and takeover'
status: To Do
assignee: []
created_date: '2026-12-22T07:39:38Z'
updated_date: '2026-12-23T20:38:52Z'
field_updated_at:
  content: '2026-12-23T20:38:52.109Z'
  labels: '2026-12-23T20:38:52.109Z'
labels:
  - phase-2
  - tools
  - ui
milestone: m-2
dependencies:
  - TASK-21.5
references:
  - plans/01-platform-plan-v3.md
  - internal/bugfix/README.md
  - >-
    docs/adr/0040-tada-works-unattended-a-person-releases-the-work-and-merges-on-github.md
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 67180
workflow_history:
  - at: '2026-12-22T07:39:39Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A person can already send a message to the agent of a step and interrupt it, but only on the command line. Plan v3 section 7 also wants pause, resume and takeover, where a person continues on the branch of the run, with their own assistant on their own machine (ADR-0040). Taking over uses "take an item" of the shared backlog (29.2), so that tada and the person never work on it at the same time.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A person can pause and resume a run by a signal, and a paused run holds no sandbox
- [ ] #2 Takeover stops the agent, makes the person the one who has the item, and gives them access to the branch of the run
- [ ] #3 A person can continue on the branch on their own machine and hand it back, and the result passes the same gates and the reviewer
- [ ] #4 Every intervention is recorded with person, time and step, and 21.25 counts such a change as changed by a person
- [ ] #5 A message, an interruption, a pause, a resume and a takeover are possible on the page of a run too
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: takes over the steering on the pages from 21.21, which is archived.
<!-- SECTION:NOTES:END -->
