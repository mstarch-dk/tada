---
id: TASK-35.2
title: 'Documentation: guide for users'
status: To Do
assignee: []
created_date: '2026-12-23T20:49:07Z'
updated_date: '2026-12-23T20:53:16Z'
field_updated_at:
  content: '2026-12-23T20:53:16.459Z'
labels:
  - documentation
dependencies:
  - TASK-35.1
parent_task_id: TASK-35
priority: medium
type: docs
ordinal: 114000
workflow_history:
  - at: '2026-12-23T20:49:07Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Login, runs, backlog, plans and rework are described in docs/dev-setup.md, with commands for a development checkout and scripted models. Nothing explains the pages to somebody who releases work or approves a change.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 docs/guide has pages for getting started, the backlog, runs, the decision, and all commands with the role that each needs
- [ ] #2 The user sections of docs/dev-setup.md have moved there, and links to them follow
- [ ] #3 A unit test fails when a command of the tada client is missing in docs/guide/commands.md
- [ ] #4 The guide was followed on the local stack from login to the page of the decision, on the pages and on the command line. The approval itself was not: tada refuses it for a run with a scripted model, so the guide shows it from the code and the tests, and says so
<!-- AC:END -->
