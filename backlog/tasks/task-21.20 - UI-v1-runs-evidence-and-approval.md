---
id: TASK-21.20
title: 'UI v1: runs, evidence and approval'
status: To Do
assignee: []
created_date: '2026-12-22T07:39:40Z'
labels:
  - phase-2
  - ui
  - pilot
milestone: m-2
dependencies: []
references:
  - web/README.md
  - internal/promotion/README.md
  - docs/threat-model.md
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 67200
workflow_history:
  - at: '2026-12-22T07:39:40Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The owner reviews and approves through the command line, and the evidence is text. Phase 2 adds more of it: findings, tiers, criteria. web/ is empty. The first version shows what exists today and approves through the same API, so it needs no other phase 2 task. Agent text in a page can attack its reader (T12).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 web is a React and TypeScript app with a Connect-ES client generated from proto, and login goes through Dex
- [ ] #2 It lists work items and runs, and a run page shows steps, cost, gates with evidence and what was not checked, the diff and findings
- [ ] #3 A person approves or rejects exactly one tree, through the same API as tada approve
- [ ] #4 Text of agents is rendered as text, shown by a test with hostile content
- [ ] #5 After the owner's yes, it runs on the pilot platform server behind the login
<!-- AC:END -->
