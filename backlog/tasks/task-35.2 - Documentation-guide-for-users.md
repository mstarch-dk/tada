---
id: TASK-35.2
title: 'Documentation: guide for users'
status: Done
assignee: []
created_date: '2026-12-23T20:49:07Z'
updated_date: '2026-12-23T21:16:54Z'
field_updated_at:
  content: '2026-12-23T21:16:54.913Z'
  status: '2026-12-23T21:16:54.913Z'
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
  - at: '2026-12-23T21:16:54Z'
    from: To Do
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Login, runs, backlog, plans and rework are described in docs/dev-setup.md, with commands for a development checkout and scripted models. Nothing explains the pages to somebody who releases work or approves a change.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 docs/guide has pages for getting started, the backlog, runs, the decision, and all commands with the role that each needs
- [x] #2 The user sections of docs/dev-setup.md have moved there, and links to them follow
- [x] #3 A unit test fails when a command of the tada client is missing in docs/guide/commands.md
- [x] #4 The guide was followed on the local stack from login to the page of the decision, on the pages and on the command line. The approval itself was not: tada refuses it for a run with a scripted model, so the guide shows it from the code and the tests, and says so
<!-- AC:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
docs/guide has five pages, and docs/dev-setup.md keeps only what differs in the local stack. A test in cmd/tada finds a command without a row. Followed on the local stack on 2026-12-23: login, items, a scripted run to staging, review, the refused approval, the rejection, and on the pages the backlog, an item, the run and the list for a release. Not tried: a release, a plan and an approval.
<!-- SECTION:FINAL_SUMMARY:END -->
