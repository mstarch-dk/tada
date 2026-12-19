---
id: TASK-12.13
title: Command line for the pilot
status: To Do
assignee: []
created_date: '2026-12-19T20:42:00Z'
labels:
  - phase-1
  - cli
milestone: m-1
dependencies:
  - TASK-12.10
  - TASK-9
references:
  - docs/adr/0019-dex-for-people-and-own-credentials-for-each-run.md
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-12
priority: medium
type: feature
ordinal: 54000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
There is no UI before phase 2, so the command line is the only way to use the pilot. The owner must be able to follow a run and to stop it without reading logs on a server. Commands follow the flow and grow with it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Create a work item, start a run, follow it live, send a message, interrupt, stop, approve and reject all work against compose
- [ ] #2 A finished or failed run shows why it ended, what it cost, and where its patch, transcript and gate results are
- [ ] #3 Text from agents and repositories cannot send control characters to the terminal
- [ ] #4 A command without the needed role is refused with a clear message
<!-- AC:END -->
