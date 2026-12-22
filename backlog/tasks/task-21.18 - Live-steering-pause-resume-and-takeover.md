---
id: TASK-21.18
title: 'Live steering: pause, resume and takeover'
status: To Do
assignee: []
created_date: '2026-12-22T07:39:38Z'
labels:
  - phase-2
  - tools
milestone: m-2
dependencies:
  - TASK-21.5
references:
  - plans/01-platform-plan-v3.md
  - internal/bugfix/README.md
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
A person can already send a message to the agent of a step (run_messages, TASK-12.13) and stop runs. Plan v3 section 7 also wants pause, resume and takeover, where a person continues on the branch of the run, and the intervention is recorded as feedback.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A person can pause and resume a run by a signal, and a paused run holds no sandbox
- [ ] #2 Takeover stops the agent and gives the person access to the branch of the run
- [ ] #3 Every intervention is recorded with person, time and step
<!-- AC:END -->
